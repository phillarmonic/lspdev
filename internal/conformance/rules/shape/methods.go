package shape

import (
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
)

// unknownMethod: a request or notification names a method the version
// defines. Extensions are legal, so this is informational; $/ methods are
// left to LSP-BASE-007.
type unknownMethod struct{}

func (unknownMethod) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SHAPE-001", Title: "Methods are defined by the specification",
		Severity: engine.SeverityInfo, Versions: both, Section: "metaModel",
	}
}

func (unknownMethod) Check(o *engine.Observation) {
	m := o.Message
	if m == nil || m.Method == "" || isDollar(m.Method) {
		return
	}
	if _, ok := lookup(o, m.Method); !ok {
		o.Report("/method", "%s is not a method of LSP %s", m.Method, o.Session.Version)
	}
}

// direction: a side sends only the methods the metaModel lets it send.
type direction struct{}

func (direction) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SHAPE-002", Title: "Each side sends only the methods meant for its direction",
		Severity: engine.SeverityError, Versions: both, Section: "messageDocumentation",
	}
}

func (direction) Check(o *engine.Observation) {
	m := o.Message
	if m == nil || m.Method == "" {
		return
	}
	def, ok := lookup(o, m.Method)
	if !ok || def.Direction == protocol.Both {
		return
	}
	want := protocol.ClientToServer
	if o.From == engine.Server {
		want = protocol.ServerToClient
	}
	if def.Direction != want {
		o.Report("/method", "the %s sent %s %s, which only the %s sends", o.From, kind(m), m.Method, o.From.Other())
	}
}

func kind(m *jsonrpc.Message) string {
	if m.Kind() == jsonrpc.KindRequest {
		return "request"
	}
	return "notification"
}
