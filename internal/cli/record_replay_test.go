package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/testkit"
)

const labRecording = "../../testdata/recordings/lab-session.jsonl"

func TestRecordConvertThenTest(t *testing.T) {
	out := filepath.Join(t.TempDir(), "suite")
	lab := testkit.LabSpec(t).Argv
	code, stdout, stderr := run(append([]string{"record", "convert", "--out", out, labRecording, "--"}, lab...)...)
	if code != 0 || !strings.Contains(stdout, "13 steps, 1 fixtures") {
		t.Fatalf("convert %d\n%s%s", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(out, "workspace", "main.lab")); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr = run("test", filepath.Join(out, "suite.yaml")); code != 0 {
		t.Fatalf("test %d\n%s%s", code, stdout, stderr)
	}
	// A second conversion into the same place is refused.
	if code, _, stderr = run(append([]string{"record", "convert", "--out", out, labRecording, "--"}, lab...)...); code != 2 || !strings.Contains(stderr, "already exists") {
		t.Fatalf("second convert %d %s", code, stderr)
	}
}

func TestRecordUsage(t *testing.T) {
	for _, args := range [][]string{
		{"record", "nope"},
		{"record", "convert", labRecording},
		{"record", "convert", "--out", "x"},
		{"record", "convert", "--out", "x", "--tcp", "h:1", labRecording, "--", "lab"},
		{"record", "convert", "--out", "x", "/nonexistent.jsonl"},
	} {
		if code, _, _ := run(args...); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

func TestReplayCommand(t *testing.T) {
	clean := testkit.LabSpec(t).Argv
	code, stdout, stderr := run(append([]string{"replay", labRecording, "--"}, clean...)...)
	if code != 0 || !strings.Contains(stdout, "0 differences") {
		t.Fatalf("clean %d\n%s%s", code, stdout, stderr)
	}
	faulted := testkit.LabSpec(t, "semantic.hover-range-elsewhere").Argv
	code, stdout, _ = run(append([]string{"--format", "json", "replay", labRecording, "--"}, faulted...)...)
	if code != 30 || !strings.Contains(stdout, `"class":"assertion"`) || !strings.Contains(stdout, `"method":"textDocument/hover"`) || !strings.Contains(stdout, `"path":"/range/`) {
		t.Fatalf("faulted %d\n%s", code, stdout)
	}
	if code, _, _ = run("replay"); code != 2 {
		t.Fatalf("no recording: exit %d", code)
	}
}
