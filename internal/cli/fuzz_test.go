package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/testkit"
)

func TestFuzzCommandFindsAndWritesAReproducer(t *testing.T) {
	out := filepath.Join(t.TempDir(), "repro.yaml")
	lab := testkit.LabSpec(t, "stress.panic-on-edit").Argv
	code, stdout, stderr := run(append([]string{"--format", "json", "fuzz", "--seed", "1", "--ext", "lab", "--out", out, "--"}, lab...)...)
	if code != 30 || !strings.Contains(stdout, `"kind":"crash"`) || !strings.Contains(stdout, `"reproducer":"`+out+`"`) || !strings.Contains(stdout, `"seed":1`) {
		t.Fatalf("exit %d\n%s%s", code, stdout, stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(b), "textDocument/didChange") {
		t.Fatalf("reproducer %s, %v", b, err)
	}
	// The reproducer fails against the lab that crashes.
	if code, stdout, _ = run("test", out); code == 0 {
		t.Fatalf("the reproducer passed:\n%s", stdout)
	}
	// A second run never overwrites it.
	if code, _, _ = run(append([]string{"fuzz", "--seed", "1", "--ext", "lab", "--out", out, "--"}, lab...)...); code != 2 {
		t.Fatalf("overwrite: exit %d", code)
	}
}

func TestFuzzCommandCleanServer(t *testing.T) {
	code, stdout, stderr := run(append([]string{"fuzz", "--seed", "5", "--runs", "1", "--ops", "50", "--ext", "lab", "--"}, testkit.LabSpec(t).Argv...)...)
	if code != 0 || !strings.Contains(stdout, "fuzzed with seed 5: 1 runs, 50 operations") || !strings.Contains(stdout, "nothing found") {
		t.Fatalf("exit %d\n%s%s", code, stdout, stderr)
	}
	if code, _, _ = run("fuzz", "--fail-on", "nope", "--", "lab"); code != 2 {
		t.Fatalf("bad --fail-on: exit %d", code)
	}
}
