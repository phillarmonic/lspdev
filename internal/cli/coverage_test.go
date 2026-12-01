package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoverageAgainstBaseline(t *testing.T) {
	code, out, errOut := run("coverage", "--spec", "3.17", "--baseline", "../../testdata/coverage/baseline.json")
	if code != 0 || !strings.Contains(out, "LSP 3.17: 227 requirements") || !strings.Contains(out, "3.17/requestMessage/MUST-001") ||
		!strings.Contains(out, "uncovered:") || !strings.Contains(out, "baseline: 0 lost, 0 gained") {
		t.Fatalf("code %d stderr %s\n%s", code, errOut, out)
	}
	base := filepath.Join(t.TempDir(), "baseline.json")
	if err := os.WriteFile(base, []byte(`{"3.17": ["3.17/shutdown/MUST_NOT-001"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = run("coverage", "--summary", "--baseline", base)
	if code != 30 || !strings.Contains(out, "lost    3.17/shutdown/MUST_NOT-001") || !strings.Contains(errOut, "coverage dropped below the baseline") {
		t.Fatalf("regression: code %d stdout %s stderr %s", code, out, errOut)
	}
	code, out, _ = run("--format", "json", "coverage", "--spec", "3.18", "--level", "must")
	if code != 0 || !strings.Contains(out, `"version":"3.18"`) || strings.Contains(out, `"level":"SHOULD","section"`) {
		t.Fatalf("json: code %d %.400s", code, out)
	}
}

func TestCoverageUsage(t *testing.T) {
	for _, args := range [][]string{{"coverage", "--spec", "3.16"}, {"coverage", "--level", "shall"}, {"coverage", "extra"}} {
		if code, _, _ := run(args...); code != 2 {
			t.Errorf("%v: code %d", args, code)
		}
	}
}
