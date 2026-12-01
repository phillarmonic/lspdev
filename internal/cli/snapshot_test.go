package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/testkit"
)

func TestTwoSnapshotsAreByteIdentical(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.json"), filepath.Join(dir, "b.json")
	for _, out := range []string{a, b} {
		if code, _, errOut := run("snapshot", "--out", out, "--", testkit.LabLSP(t)); code != 0 {
			t.Fatalf("code %d stderr=%s", code, errOut)
		}
	}
	ab, _ := os.ReadFile(a)
	bb, _ := os.ReadFile(b)
	if len(ab) == 0 || string(ab) != string(bb) {
		t.Fatalf("snapshots differ:\n%s\n%s", ab, bb)
	}
	// The committed fixture is the same interface, byte for byte.
	golden, err := os.ReadFile(filepath.Join(testkit.ModuleRoot(), "testdata", "snapshots", "lab-vscode-3.17.json"))
	if err != nil || string(golden) != string(ab) {
		t.Fatalf("testdata/snapshots/lab-vscode-3.17.json is stale (%v); rewrite it with lspdev snapshot --out:\n%s", err, ab)
	}
	if code, out, _ := run("diff", a, b); code != 0 || !strings.Contains(out, ": equal\n") {
		t.Fatalf("code %d out:\n%s", code, out)
	}
}

func TestDiffExits40WhenAProviderIsRemoved(t *testing.T) {
	base := filepath.Join(testkit.ModuleRoot(), "testdata", "snapshots", "lab-vscode-3.17.json")
	code, out, errOut := run("diff", base, "--", testkit.LabLSP(t), "--fault", "interface.no-hover-provider")
	if code != 40 {
		t.Fatalf("code %d stderr=%s out:\n%s", code, errOut, out)
	}
	for _, want := range []string{"! breaking  removal  /capabilities/hoverProvider  was true", "1 change, 1 failing"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	code, out, _ = run("--format", "json", "diff", "--fail-on", "breaking", base, "--", testkit.LabLSP(t), "--fault", "interface.no-hover-provider")
	if code != 40 || !strings.Contains(out, `"class":"interface_change","exit_code":40`) || !strings.Contains(out, `"path":"/capabilities/hoverProvider"`) {
		t.Fatalf("code %d json %s", code, out)
	}
	// Ignoring the path lets the same change pass.
	if code, out, _ := run("diff", "--ignore", "/capabilities/hoverProvider", base, "--", testkit.LabLSP(t), "--fault", "interface.no-hover-provider"); code != 0 {
		t.Fatalf("code %d out:\n%s", code, out)
	}
}

func TestUnsettledSnapshotIsIncomplete(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "base.json")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := run("snapshot", "--quiet", "10s", "--settle-timeout", "100ms", "--out", out, "--", testkit.LabLSP(t))
	if code != 60 || !strings.Contains(errOut, "left as it was") {
		t.Fatalf("code %d stderr=%s", code, errOut)
	}
	if b, _ := os.ReadFile(out); string(b) != "keep" {
		t.Fatalf("an incomplete capture replaced the baseline: %s", b)
	}
	base := filepath.Join(testkit.ModuleRoot(), "testdata", "snapshots", "lab-vscode-3.17.json")
	code, stdout, _ := run("diff", "--quiet", "10s", "--settle-timeout", "100ms", base, "--", testkit.LabLSP(t))
	if code != 60 || !strings.Contains(stdout, ": indeterminate\n") {
		t.Fatalf("code %d out:\n%s", code, stdout)
	}
}
