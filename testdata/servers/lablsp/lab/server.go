package lab

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// null is the JSON null result: "no hover here", "no definition", or the
// result of a void request. Notifications ignore it.
var null = protocol.Null{}

type handler func(s *server, ctx context.Context, m *jsonrpc.Message) (any, error)

// handlers maps every method the server implements. Requests not listed
// get MethodNotFound; notifications not listed are ignored.
var handlers = map[string]handler{
	"initialize":                       (*server).initialize,
	"initialized":                      (*server).initialized,
	"shutdown":                         (*server).shutdownRequest,
	"$/setTrace":                       ignore,
	"textDocument/didOpen":             (*server).didOpen,
	"textDocument/didChange":           (*server).didChange,
	"textDocument/didClose":            (*server).didClose,
	"textDocument/hover":               (*server).hover,
	"textDocument/completion":          (*server).completion,
	"completionItem/resolve":           (*server).completionResolve,
	"textDocument/definition":          (*server).definition,
	"textDocument/references":          (*server).references,
	"textDocument/documentSymbol":      (*server).documentSymbol,
	"textDocument/foldingRange":        (*server).foldingRange,
	"textDocument/rename":              (*server).rename,
	"textDocument/formatting":          (*server).formatting,
	"textDocument/semanticTokens/full": (*server).semanticTokens,
	"textDocument/diagnostic":          (*server).pullDiagnostics,
	"workspace/diagnostic":             (*server).workspaceDiagnostics,
	"textDocument/codeAction":          (*server).codeAction,
	"codeAction/resolve":               (*server).codeActionResolve,
	"workspace/executeCommand":         (*server).executeCommand,
}

// server is one lab session. Notifications run on the read loop in order;
// requests run concurrently, so state sits behind mu.
type server struct {
	log    io.Writer
	conn   *jsonrpc.Conn
	faults faultSet
	docs   map[string]*document.Document
	exitCh chan int
	wire   *wire
	open   *inflight
	enc    document.Encoding
	caps   lsp317.ClientCapabilities
	mu     sync.Mutex
	inited bool
	closed bool
	// hung is set by stress.hang-on-cancel once a cancel arrives.
	hung atomic.Bool
}

func newServer(fs faultSet, log io.Writer) *server {
	return &server{
		faults: fs,
		log:    log,
		docs:   map[string]*document.Document{},
		exitCh: make(chan int, 1),
		wire:   &wire{},
		open:   newInflight(),
		enc:    document.UTF16,
	}
}

// serve runs until the client sends exit or the stream closes, and
// returns the exit code. A stream that closes without exit counts as an
// exit without shutdown. After exit it returns at once rather than closing
// the connection: a read blocked on a terminal or pipe stdin cannot be
// interrupted, and the caller ends the process anyway.
func (s *server) serve(ctx context.Context, stream io.ReadWriteCloser) int {
	s.conn = jsonrpc.NewConn(faultStream{stream, s.wire, s.open}, jsonrpc.Options{Handler: s.handle, Tap: s.track}) //nolint:contextcheck // the read loop owns its context
	select {
	case code := <-s.exitCh:
		return code
	case <-s.conn.Done():
		return s.exitCode()
	case <-ctx.Done():
		return 1
	}
}

// track runs on the read loop, before a request is handed to its
// goroutine, so a request read before shutdown is always open by the time
// shutdown drains.
func (s *server) track(ev jsonrpc.Event) {
	m := ev.Message
	if ev.Direction == jsonrpc.Inbound && m != nil {
		s.stressTrack(m)
	}
	if ev.Direction == jsonrpc.Inbound && m != nil && m.Kind() == jsonrpc.KindRequest && m.Method != "shutdown" {
		s.open.begin(m.ID.String())
	}
}

// handle applies the lifecycle gate, then dispatches.
func (s *server) handle(ctx context.Context, m *jsonrpc.Message) (any, error) {
	request := m.ID != nil
	if m.Method == "exit" {
		s.exit()
		return null, nil
	}
	s.mu.Lock()
	inited, closed := s.inited, s.closed
	s.mu.Unlock()
	switch {
	case !inited && m.Method != "initialize" && !s.faults.on(faultAnswerBeforeInitialize):
		if request {
			return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeServerNotInitialized, Message: "server not initialized"}
		}
		return null, nil
	case closed && request && !s.faults.on(faultAnswerAfterShutdown):
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidRequest, Message: "server is shutting down"}
	}
	s.slowFault(ctx, m)
	if err := s.stressFault(ctx, m); err != nil {
		return nil, err
	}
	if s.answersDollarRequest(m) {
		return null, nil
	}
	if res, err := s.shapeFault(m); res != nil || err != nil {
		return res, err
	}
	if res, err := s.capabilityFault(m); res != nil || err != nil {
		return res, err
	}
	if res, err := s.semanticFault(m); res != nil || err != nil {
		return res, err
	}
	h, ok := handlers[m.Method]
	if !ok {
		if request {
			return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeMethodNotFound, Message: "method not found: " + m.Method}
		}
		return null, nil
	}
	return h(s, ctx, m)
}

func ignore(*server, context.Context, *jsonrpc.Message) (any, error) { return null, nil }

// shutdownRequest answers once every earlier request is answered, so no
// response is still in flight when exit ends the process.
func (s *server) shutdownRequest(context.Context, *jsonrpc.Message) (any, error) {
	s.open.drain(5 * time.Second)
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	return null, nil
}

// exit reports code 0 after shutdown and 1 without it, as the spec asks.
func (s *server) exit() {
	select {
	case s.exitCh <- s.exitCode():
	default:
	}
}

func (s *server) exitCode() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.faults.on(faultExitZeroWithoutShutdown) {
		return 0
	}
	return 1
}

// decode reads params into T, failing with InvalidParams.
func decode[T any](m *jsonrpc.Message) (T, error) {
	var v T
	if err := json.Unmarshal(m.Params, &v); err != nil {
		return v, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
	}
	return v, nil
}

// doc returns a snapshot of an open document and its analysis.
func (s *server) doc(uri string) (*document.Document, *analysis, error) {
	s.mu.Lock()
	d, ok := s.docs[uri]
	if ok {
		d = d.Clone()
	}
	s.mu.Unlock()
	if !ok {
		return nil, nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidParams, Message: "document not open: " + uri}
	}
	return d, analyze(d.Content()), nil
}

func (s *server) logf(format string, args ...any) {
	_, _ = fmt.Fprintf(s.log, "lablsp: "+format+"\n", args...)
}
