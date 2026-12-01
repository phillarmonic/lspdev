package base

import (
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// jsonrpcVersion: every message carries "jsonrpc": "2.0".
type jsonrpcVersion struct{}

func (jsonrpcVersion) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-BASE-001", Title: `Every message carries "jsonrpc": "2.0"`,
		Severity: engine.SeverityError, Versions: both, Section: "abstractMessage",
	}
}

func (jsonrpcVersion) Check(o *engine.Observation) {
	if m := o.Message; m != nil && m.JSONRPC != jsonrpc.Version {
		o.Report("/jsonrpc", `jsonrpc is %q, not "2.0"`, m.JSONRPC)
	}
}

// framing: the header part follows the base protocol. The reader records
// every departure as an anomaly; this rule reports a frame's anomalies
// together, once per frame.
type framing struct{}

func (framing) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-BASE-002", Title: "Frames follow the base protocol header rules",
		Severity: engine.SeverityError, Versions: both, Section: "headerPart",
	}
}

// accepted are anomalies the specification tolerates.
var accepted = []jsonrpc.AnomalyKind{jsonrpc.LegacyCharset}

func (framing) Check(o *engine.Observation) {
	var kinds []string
	for _, a := range o.Event.Anomalies {
		if !slices.Contains(accepted, a.Kind) {
			kinds = append(kinds, a.String())
		}
	}
	if len(kinds) > 0 {
		o.Report("", "malformed frame: %s", strings.Join(kinds, "; "))
	}
}

// resultOrError: a response carries exactly one of result and error.
type resultOrError struct{}

func (resultOrError) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-BASE-005", Title: "A response carries a result or an error, never both",
		Severity: engine.SeverityError, Versions: both, Section: "responseMessage",
		Requirements: slices.Concat(reqs("responseMessage/MUST-001"), reqs("responseMessage/MUST_NOT-001")),
	}
}

func (resultOrError) Check(o *engine.Observation) {
	m := o.Message
	if m == nil || m.Method != "" || m.ID == nil {
		return
	}
	switch {
	case m.Result != nil && m.Error != nil:
		o.Report("/result", "the response carries both a result and an error")
	case m.Result == nil && m.Error == nil:
		o.Report("", "the response carries neither a result nor an error")
	}
}
