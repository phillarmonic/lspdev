package base_test

import (
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/conformance/conftest"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/base"
)

func TestCleanLabBreaksNoBaseRule(t *testing.T) {
	for _, v := range engine.Versions {
		t.Run(v, func(t *testing.T) {
			conftest.ExpectNone(t, conftest.Start(t, v).Clean())
		})
	}
}

// documentSymbolFault runs a session whose one documentSymbol request
// meets fault, and returns the report.
func documentSymbolFault(t *testing.T, fault string) *engine.Report {
	t.Helper()
	r := conftest.Start(t, "3.17", fault)
	r.Initialize()
	r.OpenLab()
	_, _ = r.DocumentSymbol(0)
	r.Shutdown(true)
	return r.Report()
}

func TestFaults(t *testing.T) {
	tests := []struct {
		fault, rule, method, path, message string
	}{
		{"base.wrong-jsonrpc-version", "LSP-BASE-001", "textDocument/documentSymbol", "/jsonrpc", `jsonrpc is "1.0"`},
		{"base.lf-headers", "LSP-BASE-002", "textDocument/documentSymbol", "", "malformed frame: lf-separator"},
		{"base.duplicate-response", "LSP-BASE-004", "", "/id", "answers no open request"},
		{"base.no-result-or-error", "LSP-BASE-005", "textDocument/documentSymbol", "", "neither a result nor an error"},
		{"base.result-and-error", "LSP-BASE-005", "textDocument/documentSymbol", "/result", "both a result and an error"},
		{"base.reserved-error-code", "LSP-BASE-006", "textDocument/documentSymbol", "/error/code", "error code -32850 is in a reserved range"},
		{"base.spurious-request-cancelled", "LSP-BASE-008", "textDocument/documentSymbol", "/error/code", "never cancelled"},
	}
	for _, tt := range tests {
		t.Run(tt.fault, func(t *testing.T) {
			v := conftest.ExpectOne(t, documentSymbolFault(t, tt.fault), tt.rule)
			if v.Method != tt.method || v.Path != tt.path || !strings.Contains(v.Message, tt.message) || v.From != engine.Server {
				t.Fatalf("violation = %+v", v)
			}
		})
	}
}

func TestUnansweredRequest(t *testing.T) {
	r := conftest.Start(t, "3.17", "base.no-response")
	r.Initialize()
	r.OpenLab()
	r.Go("textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": conftest.LabURI}})
	r.Shutdown(true)
	v := conftest.ExpectOne(t, r.Report(), "LSP-BASE-003")
	if v.Method != "textDocument/documentSymbol" || v.Seq == 0 || !strings.Contains(v.Message, "the server never answered") {
		t.Fatalf("violation = %+v", v)
	}
}

func TestCancelledRequestStillAnswered(t *testing.T) {
	// The clean server answers a cancelled request with RequestCancelled.
	r := conftest.Start(t, "3.17")
	r.Initialize()
	r.OpenLab()
	if _, err := r.Call(time.Nanosecond, "textDocument/documentSymbol", map[string]any{"textDocument": map[string]any{"uri": conftest.LabURI}}); err == nil {
		t.Skip("the request finished before it could be cancelled")
	}
	r.Shutdown(true)
	conftest.ExpectNone(t, r.Report())

	r = conftest.Start(t, "3.17", "base.ignore-cancelled")
	r.Initialize()
	r.OpenLab()
	if _, err := r.DocumentSymbol(200 * time.Millisecond); err == nil {
		t.Fatal("the faulty server answered")
	}
	r.Shutdown(true)
	v := conftest.ExpectOne(t, r.Report(), "LSP-BASE-009")
	if !strings.Contains(v.Message, "was cancelled and never answered") {
		t.Fatalf("violation = %+v", v)
	}
}

func TestDollarRequestAnswered(t *testing.T) {
	r := conftest.Start(t, "3.18", "base.answer-dollar-request")
	r.Initialize()
	if _, err := r.Call(0, "$/lspdev/probe", nil); err != nil {
		t.Fatal(err)
	}
	r.Shutdown(true)
	v := conftest.ExpectOne(t, r.Report(), "LSP-BASE-007")
	if v.Method != "$/lspdev/probe" || v.Spec != "3.18" {
		t.Fatalf("violation = %+v", v)
	}
}
