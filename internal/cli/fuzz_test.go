package cli_test

import (
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/testkit"
)

// fuzzJSON is the part of fuzz's JSON result the tests read.
type fuzzJSON struct {
	Result struct {
		Reproducer string `json:"reproducer"`
		Finding    struct {
			Kind string `json:"kind"`
		} `json:"finding"`
		Seed int `json:"seed"`
	} `json:"result"`
	ExitCode int `json:"exit_code"`
}

func TestFuzzCommandFindsAndWritesAReproducer(t *testing.T) {
	out := filepath.Join(t.TempDir(), "repro.yaml")
	lab := testkit.LabSpec(t, "stress.panic-on-edit").Argv
	code, stdout, stderr := run(append([]string{"--format", "json", "fuzz", "--seed", "1", "--ext", "lab", "--out", out, "--"}, lab...)...)
	// The reproducer path is compared as a decoded field: on Windows the raw
	// JSON escapes the path's backslashes, so a substring match would miss it.
	var got fuzzJSON
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("exit %d, not JSON: %v\n%s%s", code, err, stdout, stderr)
	}
	if code != 30 || got.ExitCode != 30 || got.Result.Finding.Kind != "crash" || got.Result.Seed != 1 || got.Result.Reproducer != out {
		t.Fatalf("exit %d: %+v\n%s", code, got, stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(b), "textDocument/didChange") {
		t.Fatalf("reproducer %s, %v", b, err)
	}
	// The reproducer fails against the lab that crashes.
	if code, stdout, stderr = run("test", out); code == 0 {
		repro, _ := os.ReadFile(out)
		t.Fatalf("the reproducer passed:\n%s%s\n--- reproducer ---\n%s", stdout, stderr, repro)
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
