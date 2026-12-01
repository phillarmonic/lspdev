package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/testkit"
)

// labDoc has one undefined name, z, at line 2 column 13.
const labDoc = "let x = 1\nlet y = x + z\n"

func labFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "main.lab")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestInspectLab(t *testing.T) {
	code, out, errOut := run("inspect", "--", testkit.LabLSP(t))
	if code != 0 {
		t.Fatalf("code %d stderr=%s", code, errOut)
	}
	for _, want := range []string{"Server:     lablsp 0.1.0", "Encoding:   utf-16", `"hoverProvider": true`, "lab-watch  workspace/didChangeWatchedFiles", "Exit code:  0"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestInspectJSON(t *testing.T) {
	code, out, errOut := run("--format", "json", "inspect", "--client", "neovim", "--", testkit.LabLSP(t))
	if code != 0 {
		t.Fatalf("code %d stderr=%s", code, errOut)
	}
	for _, want := range []string{`{"ok":true,"command":"inspect","result":{`, `"positionEncoding":"utf-8"`, `"clientProfile":"neovim"`, `"exit":{"code":0,"known":true,"forced":false}`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
	if strings.Count(out, "\n") != 1 {
		t.Fatalf("JSON mode printed more than one line:\n%s", out)
	}
}

func TestServerThatCannotStartExitsTen(t *testing.T) {
	code, out, errOut := run("inspect", "--", filepath.Join(t.TempDir(), "no-such-server"))
	if code != 10 || out != "" || !strings.HasPrefix(errOut, "lspdev: ") {
		t.Fatalf("code %d stdout %q stderr %q", code, out, errOut)
	}
}

func TestMalformedInitializeResultExitsTwenty(t *testing.T) {
	code, _, errOut := run("inspect", "--", testkit.LabLSP(t), "--fault", "lifecycle.malformed-initialize-result")
	if code != 20 || !strings.Contains(errOut, "decode initialize result") {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	code, out, _ := run("--format", "json", "inspect", "--", testkit.LabLSP(t), "--fault", "lifecycle.malformed-initialize-result")
	if code != 20 || !strings.Contains(out, `"class":"protocol","exit_code":20`) {
		t.Fatalf("code %d json %s", code, out)
	}
}

func TestExitZeroWithoutShutdownStillPassesInspect(t *testing.T) {
	// The fault only changes the code without shutdown; inspect shuts down.
	code, _, errOut := run("inspect", "--", testkit.LabLSP(t), "--fault", "lifecycle.exit-zero-without-shutdown")
	if code != 0 {
		t.Fatalf("code %d stderr %s", code, errOut)
	}
}

func TestActionsApplyDiff(t *testing.T) {
	f := labFile(t, labDoc)
	code, out, errOut := run("actions", f+":2:13", "--apply", "1", "--diff", "--", testkit.LabLSP(t))
	if code != 0 {
		t.Fatalf("code %d stderr=%s", code, errOut)
	}
	want := "1. Define z  (quickfix, preferred)\n" +
		"2. Define all undefined names  (source.fixAll, command lab.defineAll)\n" +
		"3. Move definitions to defs.lab  (refactor.extract)\n" +
		"\nApplied 1. Define z\n\n" +
		"--- a/" + f + "\n+++ b/" + f + "\n" +
		"@@ -1,2 +1,3 @@\n+let z = 0\n let x = 1\n let y = x + z\n"
	if out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
	if b, _ := os.ReadFile(f); string(b) != labDoc {
		t.Fatalf("actions wrote to disk: %q", b)
	}
}

func TestActionsApplyCommandByTitle(t *testing.T) {
	f := labFile(t, labDoc)
	code, out, errOut := run("actions", f+":2:13", "--apply", "Define all undefined names", "--diff", "--", testkit.LabLSP(t))
	if code != 0 || !strings.Contains(out, "+let z = 0\n") {
		t.Fatalf("code %d stderr=%s out:\n%s", code, errOut, out)
	}
}

func TestActionsUnknownTitleIsUsage(t *testing.T) {
	f := labFile(t, labDoc)
	code, _, errOut := run("actions", f+":2:13", "--apply", "Nope", "--", testkit.LabLSP(t))
	if code != 2 || !strings.Contains(errOut, `"Define z"`) {
		t.Fatalf("code %d stderr %s", code, errOut)
	}
}

func TestHoverWithMarker(t *testing.T) {
	f := labFile(t, "let x = 1\nlet y = {|use}x + z\n")
	code, out, errOut := run("hover", f+"#use", "--", testkit.LabLSP(t))
	if code != 0 || out != "```lab\nlet x = 1\n```\n" {
		t.Fatalf("code %d stderr=%s out %q", code, errOut, out)
	}
}

func TestDiagnosticsPushAndPull(t *testing.T) {
	f := labFile(t, labDoc)
	for _, extra := range [][]string{nil, {"--pull"}} {
		args := append(append([]string{"diagnostics", f}, extra...), "--", testkit.LabLSP(t))
		code, out, errOut := run(args...)
		if code != 0 || out != f+":2:13: error: undefined: z [lab undefined]\n" {
			t.Fatalf("%v: code %d stderr=%s out %q", extra, code, errOut, out)
		}
	}
}

func TestRequestWithAt(t *testing.T) {
	f := labFile(t, labDoc)
	code, out, errOut := run("--format", "json", "request", "textDocument/definition", "--at", f+":2:9", "--", testkit.LabLSP(t))
	if code != 0 || !strings.Contains(out, `"range":{"start":{"line":0,"character":4}`) {
		t.Fatalf("code %d stderr=%s out %s", code, errOut, out)
	}
}

func TestRequestErrorResponseExitsTwenty(t *testing.T) {
	code, _, errOut := run("request", "textDocument/hover", "--params", `{"textDocument":{"uri":"file:///nope.lab"},"position":{"line":0,"character":0}}`, "--", testkit.LabLSP(t))
	if code != 20 || !strings.Contains(errOut, "document not open") {
		t.Fatalf("code %d stderr %s", code, errOut)
	}
}

func TestProfileFromConfig(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "lspdev.toml")
	body := "version = 1\ndefault_profile = \"lab\"\n\n[profiles.lab]\ncommand = [\"" + filepath.ToSlash(testkit.LabLSP(t)) + "\"]\nclient_profile = \"helix\"\nsettings = '{\"lab\":{\"strict\":true}}'\n"
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run("inspect", "--config", cfg)
	if code != 0 || !strings.Contains(out, "Client:     helix, LSP 3.17") {
		t.Fatalf("code %d stderr=%s out:\n%s", code, errOut, out)
	}
	code, _, errOut = run("inspect", "--config", cfg, "--profile", "missing")
	if code != 2 || !strings.Contains(errOut, `no profile "missing"`) {
		t.Fatalf("code %d stderr %s", code, errOut)
	}
}

func TestServerCommandUsage(t *testing.T) {
	for _, args := range [][]string{
		{"hover", "--", "x"},
		{"hover", "main.lab", "--", "x"},
		{"actions", "f.lab:1:1", "--diff", "--", "x"},
		{"inspect", "--spec", "3.19", "--", "x"},
		{"inspect", "--client", "emacs", "--", "x"},
		{"diagnostics", "--", "x"},
	} {
		if code, _, errOut := run(args...); code != 2 {
			t.Errorf("%v: code %d stderr %s", args, code, errOut)
		}
	}
}
