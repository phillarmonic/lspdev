package lab

import (
	"context"
	json "encoding/json/v2"
	"time"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// Names the lab uses in the server-to-client requests it sends after
// initialized, so tests can look for them.
const (
	watchRegistrationID = "lab-watch"
	configSection       = "lab"
	indexProgressToken  = "lab/index"
)

// initialized starts the server-to-client traffic a real server sends
// once the client is ready: it registers a file watcher, reads its
// settings, and reports indexing progress, each only when the client
// advertised support. The calls run off the read loop, which has to stay
// free to deliver their responses.
func (s *server) initialized(ctx context.Context, _ *jsonrpc.Message) (any, error) {
	s.shapeNotices(ctx)
	s.mu.Lock()
	caps := s.caps
	s.mu.Unlock()
	// #nosec G118 -- the work outlives the notification; startup bounds it with its own timeout.
	go s.startup(caps) //nolint:contextcheck // see above
	return null, nil
}

func (s *server) startup(caps lsp317.ClientCapabilities) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ws := caps.Workspace
	if (ws != nil && ws.DidChangeWatchedFiles != nil && isTrue(ws.DidChangeWatchedFiles.DynamicRegistration)) || s.faults.on(faultUnofferedRegistration) {
		s.registerWatcher(ctx)
	}
	if ws != nil && isTrue(ws.Configuration) {
		s.readSettings(ctx)
	}
	if (caps.Window != nil && isTrue(caps.Window.WorkDoneProgress)) || s.faults.on(faultUnofferedProgress) {
		s.reportIndexing(ctx)
	}
}

func (s *server) registerWatcher(ctx context.Context) {
	opts, err := json.Marshal(lsp317.DidChangeWatchedFilesRegistrationOptions{
		Watchers: []lsp317.FileSystemWatcher{{GlobPattern: lsp317.GlobPattern{Value: lsp317.Pattern("**/*.lab")}}},
	})
	if err != nil {
		s.logf("registerCapability: %v", err)
		return
	}
	_, err = s.conn.Call(ctx, "client/registerCapability", lsp317.RegistrationParams{
		Registrations: []lsp317.Registration{{ID: watchRegistrationID, Method: "workspace/didChangeWatchedFiles", RegisterOptions: opts}},
	})
	if err != nil {
		s.logf("registerCapability: %v", err)
	}
}

func (s *server) readSettings(ctx context.Context) {
	resp, err := s.conn.Call(ctx, "workspace/configuration", lsp317.ConfigurationParams{
		Items: []lsp317.ConfigurationItem{{Section: new(configSection)}},
	})
	if err != nil {
		s.logf("workspace/configuration: %v", err)
		return
	}
	s.logf("settings: %s", resp.Result)
}

func (s *server) reportIndexing(ctx context.Context) {
	token := lsp317.ProgressToken{Value: indexProgressToken}
	if _, err := s.conn.Call(ctx, "window/workDoneProgress/create", lsp317.WorkDoneProgressCreateParams{Token: token}); err != nil {
		s.logf("workDoneProgress/create: %v", err)
		return
	}
	steps := []any{
		lsp317.WorkDoneProgressBegin{Kind: "begin", Title: "Indexing", Percentage: new(uint32(0))},
		lsp317.WorkDoneProgressReport{Kind: "report", Message: new("lab files"), Percentage: new(uint32(50))},
		lsp317.WorkDoneProgressEnd{Kind: "end", Message: new("done")},
	}
	for _, v := range steps {
		raw, err := json.Marshal(v)
		if err != nil {
			s.logf("$/progress: %v", err)
			return
		}
		if err := s.conn.Notify(ctx, "$/progress", lsp317.ProgressParams{Token: token, Value: raw}); err != nil {
			s.logf("$/progress: %v", err)
			return
		}
	}
}

func isTrue(b *bool) bool { return b != nil && *b }
