package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/golden"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
	"github.com/phillarmonic/lspdev/internal/testkit"
)

const autofixDir = "testdata/scenarios/autofix"

func TestAutofixSuites(t *testing.T) {
	entries, err := filepath.Glob(filepath.Join(testkit.ModuleRoot(), autofixDir, "*.yaml"))
	if err != nil || len(entries) == 0 {
		t.Fatal(entries, err)
	}
	target := lab(t)
	for _, file := range entries {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".yaml"), func(t *testing.T) {
			s := load(t, filepath.Join(autofixDir, filepath.Base(file)))
			r := run(t, s, runner.Options{Target: target})
			if err := r.Err(); err != nil || r.Counts.Passed == 0 {
				t.Fatalf("%v\n%s", err, human(t, r))
			}
		})
	}
}

// TestEditedGoldenFailsWithADiff copies the quick fix suite and its
// golden tree, changes one golden file, and checks the run fails with a
// unified diff of that file.
func TestEditedGoldenFailsWithADiff(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(testkit.ModuleRoot(), autofixDir)
	suite, err := os.ReadFile(filepath.Join(src, "quickfix.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "quickfix.yaml"), suite, 0o600); err != nil {
		t.Fatal(err)
	}
	tree, err := golden.Read(filepath.Join(src, "golden", "define-z"))
	if err != nil {
		t.Fatal(err)
	}
	tree["main.lab"] = "let z = 1\nlet y = z + 1\n"
	if err = golden.Write(filepath.Join(dir, "golden", "define-z"), tree); err != nil {
		t.Fatal(err)
	}
	s, err := schema.LoadFile(filepath.Join(dir, "quickfix.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	r := run(t, s, runner.Options{Target: lab(t), Specs: []string{"3.17"}, Clients: []string{"vscode"}})
	out := human(t, r)
	if errclass.ExitCode(r.Err()) != errclass.ExitAssertion {
		t.Fatalf("%v\n%s", r.Err(), out)
	}
	for _, want := range []string{
		"the workspace differs from golden directory golden/define-z: main.lab (modified)",
		"--- golden/main.lab\n",
		"+++ workspace/main.lab\n",
		"-let z = 1\n",
		"+let z = 0\n",
		"main.lab differs from golden file golden/define-z/main.lab",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestOverlappingEditFailsWithTheSemanticRule(t *testing.T) {
	s := parse(t, `schema_version: 1
name: overlap
target: {command: [lablsp]}
workspace:
  files:
    main.lab: "let x = {[z}z{z]}\n"
cases:
  - name: apply an overlapping fix
    steps:
      - code_action: {doc: main.lab, range: z, select: {title: Fix}, apply: true}
        assert:
          - after: golden/never-read
`)
	r := run(t, s, runner.Options{Target: lab(t, "semantic.overlapping-quickfix"), Specs: []string{"3.17"}})
	out := human(t, r)
	if r.Counts.Failed != 1 {
		t.Fatalf("%v\n%s", r.Err(), out)
	}
	for _, want := range []string{
		"the server's edit breaks LSP-SEM-004, so it was not applied",
		"conformance error LSP-SEM-004",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "golden") || strings.Contains(out, "differs") {
		t.Errorf("the overlap was reported as a golden mismatch:\n%s", out)
	}
}
