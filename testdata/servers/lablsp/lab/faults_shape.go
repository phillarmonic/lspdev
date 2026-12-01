package lab

import (
	"context"
	"encoding/json/jsontext"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// Message shape faults: messages whose method, direction, or members the
// metaModel does not allow.
var (
	faultHoverContentsNumber = register("shape.hover-contents-number",
		"answers hover with contents set to the number 42")
	faultHoverStringRange = register("shape.hover-string-range",
		`answers hover with a range written as the string "0:0-0:1"`)
	faultNullResolve = register("shape.null-completion-resolve",
		"answers completionItem/resolve with null, which its result type does not allow")
	faultHoverExtraMember = register("shape.hover-extra-member",
		"adds a member the metaModel does not declare to the hover result")
	faultDiagnosticErrorData = register("shape.diagnostic-error-data",
		"fails textDocument/diagnostic with error data whose retriggerRequest is a string")
	faultUnknownMethod = register("shape.unknown-method",
		"sends a lab/indexed notification, which no LSP version defines, after initialized")
	faultWrongDirection = register("shape.wrong-direction",
		"sends textDocument/didSave, a client-to-server notification, after initialized")
	faultLogMessageType = register("shape.log-message-type",
		`sends window/logMessage with type "info" instead of a MessageType number after initialized`)
)

const labelHoverContents = `{"kind":"plaintext","value":"lab"}`

// shapeFault answers a request the way a shape fault says. A nil value
// and error means no fault applies.
func (s *server) shapeFault(m *jsonrpc.Message) (jsontext.Value, error) {
	switch {
	case m.Method == "textDocument/hover" && s.faults.on(faultHoverContentsNumber):
		return jsontext.Value(`{"contents":42}`), nil
	case m.Method == "textDocument/hover" && s.faults.on(faultHoverStringRange):
		return jsontext.Value(`{"contents":` + labelHoverContents + `,"range":"0:0-0:1"}`), nil
	case m.Method == "textDocument/hover" && s.faults.on(faultHoverExtraMember):
		return jsontext.Value(`{"contents":` + labelHoverContents + `,"lab":true}`), nil
	case m.Method == "completionItem/resolve" && s.faults.on(faultNullResolve):
		return jsontext.Value("null"), nil
	case m.Method == "textDocument/diagnostic" && s.faults.on(faultDiagnosticErrorData):
		return nil, &jsonrpc.ResponseError{
			Code: jsonrpc.CodeServerCancelled, Message: "lab fault: cancelled",
			Data: jsontext.Value(`{"retriggerRequest":"yes"}`),
		}
	}
	return nil, nil
}

// shapeNotices sends the notifications the shape faults call for once the
// client is initialized.
func (s *server) shapeNotices(ctx context.Context) {
	if s.faults.on(faultUnknownMethod) {
		_ = s.conn.Notify(ctx, "lab/indexed", map[string]any{"files": 1})
	}
	if s.faults.on(faultWrongDirection) {
		_ = s.conn.Notify(ctx, "textDocument/didSave", map[string]any{"textDocument": map[string]any{"uri": "file:///lab/main.lab"}})
	}
	if s.faults.on(faultLogMessageType) {
		_ = s.conn.Notify(ctx, "window/logMessage", map[string]any{"type": "info", "message": "lab fault"})
	}
}
