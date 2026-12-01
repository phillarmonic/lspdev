package base

import (
	"strings"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// Reserved error code ranges.
const (
	jsonrpcReservedLow = -32768 // JSON-RPC reserves -32768 to -32000
	jsonrpcReservedHi  = -32000
	lspReservedLow     = -32899 // lspReservedErrorRangeStart
	lspReservedHi      = -32800 // lspReservedErrorRangeEnd
)

// reservedErrorCodes: a code in a reserved range is one the specification
// defines. Codes outside the ranges belong to the server.
type reservedErrorCodes struct{}

func (reservedErrorCodes) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-BASE-006", Title: "Error codes in the reserved ranges are defined codes",
		Severity: engine.SeverityWarning, Versions: both, Section: "responseMessage",
	}
}

func (reservedErrorCodes) Check(o *engine.Observation) {
	m := o.Message
	if m == nil || m.Error == nil {
		return
	}
	code := m.Error.Code
	reserved := (code >= jsonrpcReservedLow && code <= jsonrpcReservedHi) || (code >= lspReservedLow && code <= lspReservedHi)
	// #nosec G115 -- a reserved code lies inside -32899..-32000, well within int32
	if reserved && !defined(o.Session.Version, int32(code)) {
		o.Report("/error/code", "error code %d is in a reserved range but the %s specification does not define it", code, o.Session.Version)
	}
}

// defined reports whether the metaModel for version names code as an
// ErrorCodes or LSPErrorCodes value.
func defined(version string, code int32) bool {
	if version == "3.17" {
		return lsp317.ErrorCodes(code).IsKnown() || lsp317.LSPErrorCodes(code).IsKnown()
	}
	return lsp318.ErrorCodes(code).IsKnown() || lsp318.LSPErrorCodes(code).IsKnown()
}

// dollarRequests: a $/ request the receiver does not implement fails with
// MethodNotFound. lspdev never implements one, so a server that answers
// lspdev's $/ request any other way breaks the rule.
type dollarRequests struct{}

func (dollarRequests) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-BASE-007", Title: "Unknown $/ requests fail with MethodNotFound",
		Severity: engine.SeverityError, Versions: both, Section: "dollarRequests",
		Requirements: reqs("dollarRequests/MUST-001"),
	}
}

func (dollarRequests) Check(o *engine.Observation) {
	m := o.Message
	if o.Request == nil || o.From != engine.Server || !strings.HasPrefix(o.Method, "$/") {
		return
	}
	if m.Error == nil || m.Error.Code != jsonrpc.CodeMethodNotFound {
		o.Report("", "%s was answered instead of failing with MethodNotFound (%d)", o.Method, jsonrpc.CodeMethodNotFound)
	}
}

// requestCancelledOnlyWhenCancelled: RequestCancelled answers a request
// its sender cancelled, not one it is still waiting for.
type requestCancelledOnlyWhenCancelled struct{}

func (requestCancelledOnlyWhenCancelled) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-BASE-008", Title: "RequestCancelled answers only cancelled requests",
		Severity: engine.SeverityWarning, Versions: both, Section: "cancelRequest",
	}
}

func (requestCancelledOnlyWhenCancelled) Check(o *engine.Observation) {
	m := o.Message
	if o.Request == nil || m.Error == nil || m.Error.Code != jsonrpc.CodeRequestCancelled || o.Cancelled {
		return
	}
	o.Report("/error/code", "%s failed with RequestCancelled (%d) but was never cancelled", o.Method, jsonrpc.CodeRequestCancelled)
}
