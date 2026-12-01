package client_test

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/diagstore"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
	"github.com/phillarmonic/lspdev/internal/transport"
)

// scripted is an in-process server for timing tests. After didOpen it
// starts indexing progress, publishes twice 100ms apart, and ends the
// progress 300ms after the second publish.
func scripted(ctx context.Context, stream io.ReadWriteCloser) error {
	var conn atomic.Pointer[jsonrpc.Conn]
	//nolint:contextcheck // the connection lives until ctx ends and Close below
	conn.Store(jsonrpc.NewConn(stream, jsonrpc.Options{Handler: func(_ context.Context, m *jsonrpc.Message) (any, error) {
		switch m.Method {
		case "initialize":
			return jsontext.Value(`{"capabilities":{}}`), nil
		case "shutdown":
			return protocol.Null{}, nil
		case "textDocument/didOpen":
			go script(ctx, conn.Load()) // ends with the script or the session
		}
		return protocol.Null{}, nil
	}}))
	<-ctx.Done()
	return conn.Load().Close()
}

func script(ctx context.Context, conn *jsonrpc.Conn) {
	progress := func(kind string) {
		_ = conn.Notify(ctx, "$/progress", lsp318.ProgressParams{
			Token: lsp318.ProgressToken{Value: "index"},
			Value: jsontext.Value(`{"kind":"` + kind + `","title":"Indexing"}`),
		})
	}
	publish := func(msg string) {
		v := int32(1)
		_ = conn.Notify(ctx, "textDocument/publishDiagnostics", lsp318.PublishDiagnosticsParams{
			URI: labURI, Version: &v,
			Diagnostics: []lsp318.Diagnostic{{Message: lsp318.DiagnosticMessage{Value: msg}}},
		})
	}
	progress("begin")
	time.Sleep(100 * time.Millisecond)
	publish("first")
	time.Sleep(100 * time.Millisecond)
	publish("second")
	time.Sleep(300 * time.Millisecond)
	progress("end")
}

func TestSettleUnderSynctest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		link := transport.Pipe(t.Context(), scripted)
		c, err := client.New(link, client.Config{})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close(context.Background()) }()
		ctx := t.Context()
		if _, err = c.Start(ctx); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if err = c.DidOpen(ctx, labURI, "lab", labDoc); err != nil {
			t.Fatal(err)
		}
		one := int32(1)
		e, err := c.SettleDiagnostics(ctx, diagstore.SettleOptions{URI: labURI, Version: &one, Quiet: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		// Progress ends at 500ms; the 200ms quiet period follows it.
		if got := time.Since(start); got != 700*time.Millisecond {
			t.Fatalf("settled after %v, want 700ms", got)
		}
		if e.Reports != 2 || e.Diagnostics[0].Message.Value != "second" {
			t.Fatalf("entry = %+v", e)
		}
	})
}

func TestPullUnchangedKeepsDiagnostics(t *testing.T) {
	c := start(t, client.Config{})
	ctx := timeout(t)
	if _, err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.DidOpen(ctx, labURI, "lab", labDoc); err != nil {
		t.Fatal(err)
	}
	one := int32(1)
	pushed, err := c.SettleDiagnostics(ctx, diagstore.SettleOptions{URI: labURI, Version: &one, Quiet: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if pushed.Source != diagstore.Push || len(pushed.Diagnostics) != 1 {
		t.Fatalf("pushed = %+v", pushed)
	}
	first, err := c.PullDiagnostics(ctx, labURI)
	if err != nil {
		t.Fatal(err)
	}
	if first.Source != diagstore.Pull || first.ResultID == "" || len(first.Diagnostics) != 1 {
		t.Fatalf("first pull = %+v", first)
	}
	second, err := c.PullDiagnostics(ctx, labURI)
	if err != nil {
		t.Fatal(err)
	}
	if second.Unchanged != 1 || second.ResultID != first.ResultID || len(second.Diagnostics) != 1 ||
		second.Diagnostics[0].Message.Value != "undefined: z" {
		t.Fatalf("unchanged pull = %+v", second)
	}
}

func TestWorkspacePullStreamsPartialResults(t *testing.T) {
	// Indexing reports three work-done progress notifications on its own, so
	// count only the progress that carries a partial result.
	var partials atomic.Int64
	c := start(t, client.Config{OnNotification: func(m *jsonrpc.Message) {
		if m.Method != "$/progress" {
			return
		}
		var p struct {
			Token any `json:"token"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return
		}
		if token, ok := p.Token.(string); ok && strings.HasPrefix(token, "lspdev/partial/") {
			partials.Add(1)
		}
	}})
	ctx := timeout(t)
	if _, err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	other := "file:///lab/other.lab"
	if err := c.DidOpen(ctx, labURI, "lab", labDoc); err != nil {
		t.Fatal(err)
	}
	if err := c.DidOpen(ctx, other, "lab", "let a = 1\n"); err != nil {
		t.Fatal(err)
	}
	before := partials.Load()
	entries, err := c.PullWorkspaceDiagnostics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Source != diagstore.Workspace || entries[1].Source != diagstore.Workspace {
		t.Fatalf("entries = %+v", entries)
	}
	if saw := partials.Load() - before; saw != 2 {
		t.Fatalf("saw %d partial results, want one per document", saw)
	}
	again, err := c.PullWorkspaceDiagnostics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range again {
		if e.Unchanged != 1 {
			t.Fatalf("second workspace pull did not reuse result ids: %+v", e)
		}
	}
}
