package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/testkit"
)

const checkWorkspace = "../../testdata/check/lab"

func TestCheckCleanLab(t *testing.T) {
	code, out, errOut := run("check", "--workspace", checkWorkspace, "--", testkit.LabLSP(t))
	if code != 0 {
		t.Fatalf("code %d stderr %s\n%s", code, errOut, out)
	}
	for _, want := range []string{"Checked lablsp 0.1.0 as vscode, LSP 3.17, utf-16: 2 files", "exercised  hoverProvider", "code actions: 4 applied in the sandbox, 0 refused", "0 errors, 0 warnings, 0 info"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestCheckFaultExitsTwentyInEveryFormat(t *testing.T) {
	lab := []string{"--", testkit.LabLSP(t), "--fault", "semantic.token-data-truncated"}
	code, out, errOut := run(append([]string{"check", "--workspace", checkWorkspace}, lab...)...)
	if code != 20 || !strings.Contains(out, "error   LSP-SEM-009") || !strings.Contains(errOut, "conformance violation") {
		t.Fatalf("text: code %d stdout %s stderr %s", code, out, errOut)
	}
	code, out, _ = run(append([]string{"--format", "json", "check", "--workspace", checkWorkspace}, lab...)...)
	if code != 20 || !strings.HasPrefix(out, `{"ok":false,"command":"check","error":`) || !strings.Contains(out, `"exit_code":20,"result":{`) || !strings.Contains(out, `"rule":"LSP-SEM-009"`) {
		t.Fatalf("json: code %d %s", code, out)
	}
	if strings.Count(out, "\n") != 1 {
		t.Fatalf("JSON mode printed more than one line:\n%s", out)
	}
	code, out, _ = run(append([]string{"check", "--workspace", checkWorkspace, "--format", "sarif", "--spec", "all"}, lab...)...)
	if code != 20 || !strings.Contains(out, `"version": "2.1.0"`) || !strings.Contains(out, `"ruleId": "LSP-SEM-009"`) ||
		!strings.Contains(out, `"clientProfile": "vscode"`) || !strings.Contains(out, `"spec": "3.18"`) {
		t.Fatalf("sarif: code %d %s", code, out)
	}
}

func TestCheckUsage(t *testing.T) {
	for _, args := range [][]string{
		{"check", "--fail-on", "never", "--", "x"},
		{"check", "--format", "yaml", "--", "x"},
		{"check", "--client", "nope", "--workspace", checkWorkspace, "--", "x"},
		{"check", "extra", "--", "x"},
		{"check", "--workspace", "no/such/dir", "--", "x"},
		{"check", "--workspace", checkWorkspace, "--root", "../../testdata", "--", "x"},
	} {
		if code, _, errOut := run(args...); code != 2 {
			t.Errorf("%v: code %d stderr %s", args, code, errOut)
		}
	}
}

// A profile's root is resolved to an absolute path against its config
// file, while --workspace stays as typed, so the same directory spelt two
// ways must still be one directory.
func TestCheckAcceptsTheSameDirectorySpeltTwoWays(t *testing.T) {
	abs, err := filepath.Abs(checkWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), "lspdev.toml")
	body := fmt.Sprintf("version = 1\n\n[profiles.lab]\ncommand = [%q]\nroot = %q\n", testkit.LabLSP(t), abs)
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run("check", "--config", cfg, "--profile", "lab", "--workspace", checkWorkspace)
	if code != 0 || !strings.Contains(out, "2 files") {
		t.Fatalf("code %d stderr %s\n%s", code, errOut, out)
	}
}

// check opens files from its root, so --root alone names the workspace
// rather than leaving it at the current directory.
func TestCheckRootNamesTheWorkspace(t *testing.T) {
	code, out, errOut := run("check", "--root", checkWorkspace, "--", testkit.LabLSP(t))
	if code != 0 || !strings.Contains(out, "2 files") {
		t.Fatalf("code %d stderr %s\n%s", code, errOut, out)
	}
}
