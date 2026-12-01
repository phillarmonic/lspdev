// Package conftest drives the lab server for rule family tests. It speaks
// raw JSON-RPC instead of going through the client, so a test can send what
// a well-behaved client never would, such as a request before initialize,
// and see every frame through a conformance engine.
package conftest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/testkit"
	"github.com/phillarmonic/lspdev/internal/transport"
)

// LabURI is the document OpenLab opens. It defines x and uses it.
const LabURI = "file:///lab/main.lab"

// Run is one lab session judged by engine.Default's rules.
type Run struct {
	T      testing.TB
	Engine *engine.Engine
	Conn   *jsonrpc.Conn
	link   *transport.Link
	// sent receives the method of every request this side writes.
	sent chan string
	// got receives the method of every request and notification the
	// server writes.
	got chan string
}

// Start launches the lab server with faults and connects to it. version
// is the LSP version the session is judged against.
func Start(t testing.TB, version string, faults ...string) *Run {
	t.Helper()
	e, err := engine.New(engine.Options{Version: version})
	if err != nil {
		t.Fatal(err)
	}
	return StartWith(t, e, faults...)
}

// StartWith is Start with an engine the caller configured.
func StartWith(t testing.TB, e *engine.Engine, faults ...string) *Run {
	t.Helper()
	link, err := transport.Stdio(t.Context(), testkit.LabSpec(t, faults...))
	if err != nil {
		t.Fatal(err)
	}
	r := &Run{T: t, Engine: e, link: link, sent: make(chan string, 64), got: make(chan string, 256)}
	r.Conn = link.Conn(jsonrpc.Options{Handler: answer, Tap: func(ev jsonrpc.Event) {
		e.Observe(ev)
		m := ev.Message
		if m == nil || m.Method == "" {
			return
		}
		ch := r.got
		if ev.Direction == jsonrpc.Outbound {
			if m.Kind() != jsonrpc.KindRequest {
				return
			}
			ch = r.sent
		}
		select {
		case ch <- m.Method:
		default:
		}
	}})
	t.Cleanup(func() { _ = link.Close(context.WithoutCancel(t.Context())) })
	return r
}

// Call sends a request and waits up to timeout for its response; zero
// means five seconds. It returns the response and its error, if any.
func (r *Run) Call(timeout time.Duration, method string, params any) (*jsonrpc.Message, error) {
	if timeout == 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.T.Context(), timeout)
	defer cancel()
	return r.Conn.Call(ctx, method, params)
}

// Go sends a request without waiting for its response, and returns once
// the request is on the wire. The response, if one ever comes, is left to
// the engine. Closing the connection abandons the wait without sending
// $/cancelRequest.
func (r *Run) Go(method string, params any) {
	r.T.Helper()
	go func() { _, _ = r.Conn.Call(context.WithoutCancel(r.T.Context()), method, params) }()
	for {
		select {
		case m := <-r.sent:
			if m == method {
				return
			}
		case <-time.After(5 * time.Second):
			r.T.Fatalf("%s was never sent", method)
		}
	}
}

// MustCall is Call that fails the test on a transport error or timeout.
// An error response is returned, not fatal.
func (r *Run) MustCall(method string, params any) *jsonrpc.Message {
	r.T.Helper()
	m, err := r.Call(0, method, params)
	if _, isResponse := errors.AsType[*jsonrpc.ResponseError](err); err != nil && !isResponse {
		r.T.Fatalf("%s: %v", method, err)
	}
	return m
}

// Notify sends a notification.
func (r *Run) Notify(method string, params any) {
	r.T.Helper()
	if err := r.Conn.Notify(r.T.Context(), method, params); err != nil {
		r.T.Fatalf("%s: %v", method, err)
	}
}

// Initialize runs initialize with empty client capabilities, then
// initialized.
func (r *Run) Initialize() {
	r.T.Helper()
	r.InitializeWith(map[string]any{})
}

// InitializeWith runs initialize with caps as the client capabilities,
// then initialized.
func (r *Run) InitializeWith(caps any) {
	r.T.Helper()
	r.MustCall("initialize", map[string]any{"processId": nil, "rootUri": nil, "capabilities": caps})
	r.Notify("initialized", map[string]any{})
}

// OpenLab opens LabURI.
func (r *Run) OpenLab() {
	r.T.Helper()
	r.Open(LabURI, "let x = 1\nx\n")
}

// Open opens a lab document at version 1.
func (r *Run) Open(uri, text string) {
	r.T.Helper()
	r.Notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "languageId": "lab", "version": 1, "text": text,
	}})
}

// DocumentSymbol is the request the base faults break.
func (r *Run) DocumentSymbol(timeout time.Duration) (*jsonrpc.Message, error) {
	return r.Call(timeout, "textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": LabURI}})
}

// Shutdown sends shutdown and, when exit is set, exit; then it waits for
// the server process to end and records its exit code.
func (r *Run) Shutdown(exit bool) {
	r.T.Helper()
	r.MustCall("shutdown", nil)
	if exit {
		r.Exit()
	}
}

// Exit sends exit, waits for the process, and records its exit code.
func (r *Run) Exit() {
	r.T.Helper()
	r.Notify("exit", nil)
	proc := r.link.Process()
	select {
	case <-proc.Done():
		r.Engine.ObserveExit(proc.ExitCode())
	case <-time.After(5 * time.Second):
		r.T.Fatal("the lab server did not exit")
	}
}

// Report closes the connection and returns the engine's report.
func (r *Run) Report() *engine.Report {
	_ = r.link.Close(context.WithoutCancel(r.T.Context()))
	return r.Engine.Report()
}

// Clean runs a complete well-behaved session: initialize, open, a
// documentSymbol request, a $/ request the server must refuse, shutdown,
// and exit.
func (r *Run) Clean() *engine.Report {
	r.T.Helper()
	r.Initialize()
	r.OpenLab()
	if _, err := r.DocumentSymbol(0); err != nil {
		r.T.Fatal(err)
	}
	if _, err := r.Call(0, "$/lspdev/probe", nil); err == nil {
		r.T.Fatal("the lab server answered a $/ request")
	}
	r.Shutdown(true)
	return r.Report()
}

// Only returns the violations of one rule.
func Only(rep *engine.Report, id string) []engine.Violation {
	var out []engine.Violation
	for _, v := range rep.Violations {
		if v.Rule == id {
			out = append(out, v)
		}
	}
	return out
}

// ExpectOne fails the test unless rep holds exactly one violation, of
// rule id, and returns it.
func ExpectOne(t testing.TB, rep *engine.Report, id string) engine.Violation {
	t.Helper()
	if len(rep.Violations) != 1 || rep.Violations[0].Rule != id {
		t.Fatalf("want exactly one %s violation, got %d:\n%s", id, len(rep.Violations), dump(rep))
	}
	return rep.Violations[0]
}

// ExpectNone fails the test when rep holds any violation.
func ExpectNone(t testing.TB, rep *engine.Report) {
	t.Helper()
	if len(rep.Violations) > 0 || len(rep.RuleErrors) > 0 {
		t.Fatalf("want no violations, got:\n%s", dump(rep))
	}
}

func dump(rep *engine.Report) string {
	var b strings.Builder
	_ = rep.Human(&b)
	return b.String()
}
