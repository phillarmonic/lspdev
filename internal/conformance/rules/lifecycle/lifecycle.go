// Package lifecycle holds the rules for the initialize, shutdown, and exit
// sequence a server goes through.
package lifecycle

import (
	"slices"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

var both = []string{"3.17", "3.18"}

func reqs(id string) []string { return []string{"3.17/" + id, "3.18/" + id} }

func init() {
	engine.Default.Register(func() engine.Rule { return &beforeInitialize{early: map[uint64]bool{}} })
	engine.Default.Register(func() engine.Rule { return quietUntilInitialized{} })
	engine.Default.Register(func() engine.Rule { return &afterShutdown{late: map[uint64]bool{}} })
	engine.Default.Register(func() engine.Rule { return &exitCode{} })
}

func isRequest(o *engine.Observation) bool {
	return o.Message != nil && o.Message.Kind() == jsonrpc.KindRequest
}

// failedWith reports whether a response is an error with code.
func failedWith(m *jsonrpc.Message, code int64) bool { return m.Error != nil && m.Error.Code == code }

// beforeInitialize: a request that arrives before initialize fails with
// ServerNotInitialized.
type beforeInitialize struct{ early map[uint64]bool }

func (*beforeInitialize) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-LIFE-001", Title: "Requests before initialize fail with ServerNotInitialized",
		Severity: engine.SeverityWarning, Versions: both, Section: "initialize",
		Requirements: reqs("initialize/SHOULD-002"),
	}
}

func (r *beforeInitialize) Check(o *engine.Observation) {
	switch {
	case o.From == engine.Client && isRequest(o) && o.Session.Phase == engine.PhaseStart:
		r.early[o.Event.Seq] = true
	case o.From == engine.Server && o.Request != nil && r.early[o.RequestSeq]:
		if !failedWith(o.Message, jsonrpc.CodeServerNotInitialized) {
			o.Report("", "%s arrived before initialize but did not fail with ServerNotInitialized (%d)", o.Method, jsonrpc.CodeServerNotInitialized)
		}
	}
}

// allowedEarly are the messages a server may send while initialize is
// being processed. $/progress reports on the request's own work-done
// token.
var allowedEarly = []string{"window/showMessage", "window/logMessage", "telemetry/event", "window/showMessageRequest", "$/progress"}

// quietUntilInitialized: until the server has answered initialize, it
// sends only the messages the specification allows during initialize.
type quietUntilInitialized struct{}

func (quietUntilInitialized) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-LIFE-002", Title: "The server sends nothing but logs and messages before answering initialize",
		Severity: engine.SeverityError, Versions: both, Section: "initialize",
	}
}

func (quietUntilInitialized) Check(o *engine.Observation) {
	m := o.Message
	if o.From != engine.Server || m == nil || m.Method == "" || o.Session.Phase >= engine.PhaseInitialized {
		return
	}
	if !slices.Contains(allowedEarly, m.Method) {
		o.Report("/method", "the server sent %s before it answered initialize", m.Method)
	}
}

// afterShutdown: a request that arrives after shutdown fails with
// InvalidRequest.
type afterShutdown struct {
	late     map[uint64]bool
	shutdown bool
}

func (*afterShutdown) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-LIFE-003", Title: "Requests after shutdown fail with InvalidRequest",
		Severity: engine.SeverityWarning, Versions: both, Section: "shutdown",
		Requirements: reqs("shutdown/SHOULD-002"),
	}
}

func (r *afterShutdown) Check(o *engine.Observation) {
	switch {
	case o.From == engine.Client && isRequest(o):
		if r.shutdown {
			r.late[o.Event.Seq] = true
		}
		r.shutdown = r.shutdown || o.Message.Method == "shutdown"
	case o.From == engine.Server && o.Request != nil && r.late[o.RequestSeq]:
		if !failedWith(o.Message, jsonrpc.CodeInvalidRequest) {
			o.Report("", "%s arrived after shutdown but did not fail with InvalidRequest (%d)", o.Method, jsonrpc.CodeInvalidRequest)
		}
	}
}

// exitCode: the server exits with 0 when shutdown came before exit, and
// with 1 otherwise. It is judged only when lspdev launched the server and
// saw it exit after an exit notification.
type exitCode struct{ shutdown, exit bool }

func (*exitCode) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-LIFE-004", Title: "The exit code says whether shutdown came first",
		Severity: engine.SeverityWarning, Versions: both, Section: "exit",
		Requirements: reqs("exit/SHOULD-001"),
	}
}

func (r *exitCode) Check(o *engine.Observation) {
	if o.From != engine.Client || o.Message == nil {
		return
	}
	switch o.Message.Method {
	case "shutdown":
		r.shutdown = r.shutdown || !r.exit
	case "exit":
		r.exit = true
	}
}

func (r *exitCode) Finish(f *engine.Finish) {
	if !r.exit || f.Session.ExitCode == nil {
		return
	}
	want, why := 1, "without a shutdown request"
	if r.shutdown {
		want, why = 0, "after shutdown"
	}
	if got := *f.Session.ExitCode; got != want {
		f.Report(0, "exit", "the server exited with code %d %s; the specification asks for %d", got, why, want)
	}
}
