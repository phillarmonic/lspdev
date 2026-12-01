package base

import (
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// everyRequestAnswered: a request gets a response before the session
// ends. Cancelled requests are left to LSP-BASE-009.
type everyRequestAnswered struct{}

func (everyRequestAnswered) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-BASE-003", Title: "Every request gets a response",
		Severity: engine.SeverityError, Versions: both, Section: "requestMessage",
		Requirements: reqs("requestMessage/MUST-001"),
	}
}

func (everyRequestAnswered) Check(*engine.Observation) {}

func (everyRequestAnswered) Finish(f *engine.Finish) {
	for _, p := range f.Session.Pending() {
		if !p.Cancelled && !endsSession(p) {
			f.ReportBy(p.From.Other(), p.Seq, p.Request.Method, "the %s never answered %s request %s", p.From.Other(), p.Request.Method, p.Request.ID)
		}
	}
}

// cancelledStillAnswered: a cancelled request still gets a response.
type cancelledStillAnswered struct{}

func (cancelledStillAnswered) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-BASE-009", Title: "A cancelled request still gets a response",
		Severity: engine.SeverityError, Versions: both, Section: "requestMessage",
		Requirements: reqs("requestMessage/MUST-001"),
	}
}

func (cancelledStillAnswered) Check(*engine.Observation) {}

func (cancelledStillAnswered) Finish(f *engine.Finish) {
	for _, p := range f.Session.Pending() {
		if p.Cancelled && !endsSession(p) {
			f.ReportBy(p.From.Other(), p.Seq, p.Request.Method, "%s request %s was cancelled and never answered", p.Request.Method, p.Request.ID)
		}
	}
}

// endsSession excuses a request lspdev could not have seen answered
// because the session ended with it: nothing follows exit.
func endsSession(p engine.Pending) bool { return p.Request.Method == "exit" }

// answersOpenRequest: every response answers a request that is still
// waiting, so nothing is answered twice and notifications get no response.
type answersOpenRequest struct{}

func (answersOpenRequest) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-BASE-004", Title: "Every response answers exactly one open request",
		Severity: engine.SeverityError, Versions: both, Section: "requestMessage",
	}
}

func (answersOpenRequest) Check(o *engine.Observation) {
	m := o.Message
	if m == nil || m.Kind() != jsonrpc.KindResponse || o.Request != nil {
		return
	}
	if m.ID == nil {
		// A null id answers a message that could not be read; that is
		// allowed only for parse and invalid-request errors.
		if m.Error == nil || (m.Error.Code != jsonrpc.CodeParseError && m.Error.Code != jsonrpc.CodeInvalidRequest) {
			o.Report("/id", "a response with a null id that is not a parse or invalid-request error")
		}
		return
	}
	o.Report("/id", "response %s answers no open request: it was already answered or never sent", m.ID)
}
