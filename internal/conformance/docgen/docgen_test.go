package docgen_test

import (
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/conformance/docgen"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all"
)

var update = flag.Bool("update", false, "rewrite docs/reference/conformance-rules.md from the registry")

const page = "../../../docs/reference/conformance-rules.md"

// The rules page must match the registry. Run with -update after adding
// or changing a rule.
func TestRulesPageHasNoDrift(t *testing.T) {
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	got, err := docgen.Render(string(b), engine.Default)
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(page, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if got != string(b) {
		t.Fatalf("%s is out of date with the rule registry; run go test ./internal/conformance/docgen -update", page)
	}
}

func TestRenderNamesMissingBlocks(t *testing.T) {
	_, err := docgen.Render("<!-- rules:NOPE -->\n<!-- /rules -->\n", engine.Default)
	if err == nil || !strings.Contains(err.Error(), "NOPE, which has no rules") || !strings.Contains(err.Error(), "no <!-- rules:BASE --> block") {
		t.Fatalf("err = %v", err)
	}
}

func TestTableMergesRequirementsAcrossVersions(t *testing.T) {
	got := docgen.Table([]engine.Meta{{
		ID: "LSP-X-001", Title: "a | b", Severity: engine.SeverityError, Section: "s", Versions: []string{"3.17", "3.18"},
		Requirements: []string{"3.17/s/MUST-001", "3.18/s/MUST-001", "3.18/s/MUST-002"},
	}})
	want := "| `LSP-X-001` | error | a \\| b | `s` | 3.17, 3.18 | `s/MUST-001`, `3.18/s/MUST-002` |\n"
	if !strings.HasSuffix(got, want) {
		t.Fatalf("got\n%s\nwant suffix\n%s", got, want)
	}
}
