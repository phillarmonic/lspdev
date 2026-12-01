package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/testkit"
)

const labSync = "../../testdata/scenarios/valid/lab-sync.yaml"

func TestTestPassesOnTheLab(t *testing.T) {
	code, out, errOut := run("test", "--client", "minimal", "--spec", "3.18", labSync, "--", testkit.LabLSP(t))
	if code != 0 {
		t.Fatalf("code %d stderr %s\n%s", code, errOut, out)
	}
	for _, want := range []string{"lab sync (" + labSync + ")", "PASS  diagnostics follow the text [minimal@3.18]", "5 cases: 4 passed, 1 skipped"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestTestConformanceFailureInEveryFormat(t *testing.T) {
	lab := []string{"--", testkit.LabLSP(t), "--fault", "semantic.diagnostic-out-of-bounds"}
	args := func(extra ...string) []string {
		return append(append([]string{"test", "--client", "vscode", "--run", "save and close"}, extra...), append([]string{labSync}, lab...)...)
	}
	code, out, errOut := run(args()...)
	if code != 20 || !strings.Contains(out, "conformance error LSP-SEM-001") || !strings.Contains(errOut, "LSP-SEM-001") {
		t.Fatalf("text: code %d stdout %s stderr %s", code, out, errOut)
	}
	code, out, _ = run(append([]string{"--format", "json"}, args()...)...)
	if code != 20 || !strings.HasPrefix(out, `{"ok":false,"command":"test","error":`) || !strings.Contains(out, `"rule":"LSP-SEM-001"`) || strings.Count(out, "\n") != 1 {
		t.Fatalf("json: code %d %s", code, out)
	}
	junit := filepath.Join(t.TempDir(), "report.xml")
	code, out, _ = run(args("--format", "junit", "--junit", junit)...)
	if code != 20 || !strings.Contains(out, `<failure message="conformance: 1 violation(s) at error or above, first LSP-SEM-001`) || !strings.Contains(out, `type="conformance"`) {
		t.Fatalf("junit: code %d %s", code, out)
	}
	if b, err := os.ReadFile(junit); err != nil || string(b) != out {
		t.Errorf("--junit file differs from the junit output: %v", err)
	}
}

func TestTestUsage(t *testing.T) {
	for _, args := range [][]string{
		{"test"},
		{"test", "no/such/suite.yaml"},
		{"test", "--format", "sarif", labSync},
		{"test", "--run", "(", labSync},
		{"test", "--tcp", "127.0.0.1:1", labSync, "--", "x"},
		{"test", "../../testdata/scenarios/invalid/steps.yaml"},
		{"test", "--client", "nope", labSync, "--", "x"},
	} {
		if code, _, errOut := run(args...); code != 2 {
			t.Errorf("%v: code %d stderr %s", args, code, errOut)
		}
	}
}
