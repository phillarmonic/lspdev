package semantic

import (
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// diagnosticsTracker follows the client's didOpen, didChange, and didClose
// so one of two checks can judge each publishDiagnostics.
type diagnosticsTracker struct {
	versions map[string]map[int32]bool
	closed   map[string]bool
	check    diagnosticsCheck
}

type diagnosticsCheck int

const (
	closedDocuments diagnosticsCheck = iota
	diagnosticVersions
)

func newDiagnosticsTracker(c diagnosticsCheck) *diagnosticsTracker {
	return &diagnosticsTracker{check: c, versions: map[string]map[int32]bool{}, closed: map[string]bool{}}
}

func (r *diagnosticsTracker) Meta() engine.Meta {
	if r.check == closedDocuments {
		// Servers may push diagnostics for files the client never opened,
		// for example project-wide ones, so only closed documents count,
		// and only diagnostics not tagged with a version the document had.
		return engine.Meta{
			ID: "LSP-SEM-002", Title: "No diagnostics for a document the client just closed",
			Severity: engine.SeverityInfo, Versions: both, Section: "textDocument_publishDiagnostics",
		}
	}
	return engine.Meta{
		ID: "LSP-SEM-003", Title: "Diagnostics name a document version the client sent",
		Severity: engine.SeverityError, Versions: both, Section: "textDocument_publishDiagnostics",
	}
}

type versioned struct {
	Version *int32 `json:"version"`
	URI     string `json:"uri"`
}

func (r *diagnosticsTracker) Check(o *engine.Observation) {
	m := o.Message
	if m == nil || m.Kind() != jsonrpc.KindNotification {
		return
	}
	if o.From == engine.Client {
		r.follow(m)
		return
	}
	if m.Method != "textDocument/publishDiagnostics" {
		return
	}
	p, ok := decode[struct {
		versioned
		Diagnostics []any `json:"diagnostics"`
	}](m.Params)
	if !ok {
		return
	}
	switch r.check {
	case closedDocuments:
		// Diagnostics tagged with a version the document had describe that
		// version: they may have crossed the didClose on the wire.
		if r.closed[p.URI] && len(p.Diagnostics) > 0 && (p.Version == nil || !r.versions[p.URI][*p.Version]) {
			o.ReportURI(p.URI, "/params/diagnostics", "%d diagnostics for %s, which the client closed", len(p.Diagnostics), p.URI)
		}
	case diagnosticVersions:
		if p.Version != nil && !r.versions[p.URI][*p.Version] {
			o.ReportURI(p.URI, "/params/version", "diagnostics for %s version %d, a version the client never sent", p.URI, *p.Version)
		}
	}
}

func (r *diagnosticsTracker) follow(m *jsonrpc.Message) {
	p, ok := decode[struct {
		TextDocument versioned `json:"textDocument"`
	}](m.Params)
	if !ok {
		return
	}
	uri := p.TextDocument.URI
	switch m.Method {
	case "textDocument/didOpen", "textDocument/didChange":
		delete(r.closed, uri)
		if r.versions[uri] == nil {
			r.versions[uri] = map[int32]bool{}
		}
		if p.TextDocument.Version != nil {
			r.versions[uri][*p.TextDocument.Version] = true
		}
	case "textDocument/didClose":
		r.closed[uri] = true
	}
}
