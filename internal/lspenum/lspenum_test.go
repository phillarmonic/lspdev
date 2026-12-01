package lspenum_test

import (
	"slices"
	"testing"

	"github.com/phillarmonic/lspdev/internal/lspenum"
)

func TestRoundTrip(t *testing.T) {
	for _, c := range []struct {
		value      any
		enum, name string
	}{
		{3.0, "CompletionItemKind", "function"},
		{13.0, "SymbolKind", "Variable"},
		{2.0, "DiagnosticTag", "deprecated"},
		{1.0, "DiagnosticSeverity", "ERROR"},
		{"quickfix", "CodeActionKind", "quickfix"},
	} {
		v, ok := lspenum.Value(c.enum, c.name)
		if !ok || v != c.value {
			t.Errorf("%s %s: %v %v", c.enum, c.name, v, ok)
		}
		if n := lspenum.Name(c.enum, v); !slices.Contains(lspenum.Names(c.enum), n) {
			t.Errorf("%s %v named %q", c.enum, v, n)
		}
	}
	if _, ok := lspenum.Value("SymbolKind", "widget"); ok {
		t.Error("widget is not a SymbolKind")
	}
	if n := lspenum.Name("SymbolKind", 999.0); n != "999" {
		t.Error(n)
	}
}
