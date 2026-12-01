package shape_test

import (
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/conformance/conftest"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/shape"
)

func TestFullCleanSessionHasNoShapeViolation(t *testing.T) {
	for _, v := range engine.Versions {
		t.Run(v, func(t *testing.T) {
			conftest.ExpectNone(t, conftest.Start(t, v).Full())
		})
	}
}

var hover = map[string]any{"textDocument": map[string]any{"uri": conftest.LabURI}, "position": map[string]any{"line": 1, "character": 0}}

// session runs initialize, opens the lab document, sends one request,
// and shuts down.
func session(t *testing.T, version, method string, params any, faults ...string) *engine.Report {
	t.Helper()
	r := conftest.Start(t, version, faults...)
	r.Initialize()
	r.OpenLab()
	if method != "" {
		_, _ = r.Call(0, method, params)
	}
	r.Shutdown(true)
	return r.Report()
}

func TestFaults(t *testing.T) {
	tests := []struct {
		params                                     any
		fault, rule, method, path, message, sender string
	}{
		{hover, "shape.hover-contents-number", "LSP-SHAPE-004", "textDocument/hover", "/result/contents", "no-matching-variant", "server"},
		{hover, "shape.hover-string-range", "LSP-SHAPE-004", "textDocument/hover", "/result/range", "wrong-type", "server"},
		{map[string]any{"label": "x"}, "shape.null-completion-resolve", "LSP-SHAPE-004", "completionItem/resolve", "/result", "null-not-allowed", "server"},
		{hover, "shape.hover-extra-member", "LSP-SHAPE-006", "textDocument/hover", "/result/lab", "unknown-property", "server"},
		{map[string]any{"textDocument": map[string]any{"uri": conftest.LabURI}}, "shape.diagnostic-error-data", "LSP-SHAPE-005", "textDocument/diagnostic", "/error/data/retriggerRequest", "wrong-type", "server"},
		{nil, "shape.unknown-method", "LSP-SHAPE-001", "lab/indexed", "/method", "is not a method of LSP", "server"},
		{nil, "shape.wrong-direction", "LSP-SHAPE-002", "textDocument/didSave", "/method", "only the client sends", "server"},
		{nil, "shape.log-message-type", "LSP-SHAPE-003", "window/logMessage", "/params/type", "wrong-type", "server"},
	}
	for _, tt := range tests {
		for _, version := range engine.Versions {
			t.Run(tt.fault+"/"+version, func(t *testing.T) {
				method := tt.method
				if tt.params == nil {
					method = "" // the fault fires on initialized
				}
				v := conftest.ExpectOne(t, session(t, version, method, tt.params, tt.fault), tt.rule)
				if v.Method != tt.method || v.Path != tt.path || !strings.Contains(v.Message, tt.message) || v.From.String() != tt.sender {
					t.Fatalf("violation = %+v", v)
				}
			})
		}
	}
}

// Strict mode turns an unknown member into a result error.
func TestStrictPromotesUnknownMembers(t *testing.T) {
	e, err := engine.New(engine.Options{Version: "3.17", Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	r := conftest.StartWith(t, e, "shape.hover-extra-member")
	r.Initialize()
	r.OpenLab()
	_, _ = r.Call(0, "textDocument/hover", hover)
	r.Shutdown(true)
	v := conftest.ExpectOne(t, r.Report(), "LSP-SHAPE-004")
	if v.Path != "/result/lab" || v.Severity != engine.SeverityError {
		t.Fatalf("violation = %+v", v)
	}
}
