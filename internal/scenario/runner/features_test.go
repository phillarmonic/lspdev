package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/testkit"
)

// TestFeatureSuites runs every suite in testdata/scenarios/features
// against the lab, in the matrix each suite declares.
func TestFeatureSuites(t *testing.T) {
	dir := filepath.Join(testkit.ModuleRoot(), "testdata", "scenarios", "features")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	target := lab(t)
	for _, e := range entries {
		t.Run(strings.TrimSuffix(e.Name(), ".yaml"), func(t *testing.T) {
			s := load(t, filepath.Join("testdata", "scenarios", "features", e.Name()))
			r := run(t, s, runner.Options{Target: target})
			if err := r.Err(); err != nil || r.Counts.Passed == 0 {
				t.Fatalf("%v\n%s", err, human(t, r))
			}
		})
	}
}

func TestUnadvertisedMethodIsACapabilityError(t *testing.T) {
	s := parse(t, `schema_version: 1
name: capability
target: {command: [lablsp]}
workspace:
  files:
    main.lab: "let {|x}x = 1\n"
cases:
  - name: signature help
    steps:
      - signature_help: {doc: main.lab, at: x}
      - hover: {doc: main.lab, at: x}
  - name: unknown command
    steps:
      - execute_command: {command: lab.nope}
  - name: inlay hints
    steps:
      - inlay_hint: {doc: main.lab}
`)
	r := run(t, s, runner.Options{Target: lab(t), Specs: []string{"3.17"}})
	out := human(t, r)
	if errclass.ExitCode(r.Err()) != errclass.ExitAssertion || r.Counts.Failed != 3 {
		t.Fatalf("%v\n%s", r.Err(), out)
	}
	for _, want := range []string{
		"step 1 (signature_help): the server does not advertise textDocument/signatureHelp: capabilities.signatureHelpProvider is not set, and no registration added it",
		`the server cannot run workspace/executeCommand: executeCommandProvider.commands does not list "lab.nope"; it lists ["lab.defineAll"]`,
		"the server does not advertise textDocument/inlayHint: capabilities.inlayHintProvider is not set",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// The failed step stops its case: the hover after it never runs.
	if n := len(r.Suites[0].Cases[0].Steps); n != 1 {
		t.Errorf("%d steps ran", n)
	}
}

func TestSnapshotStepMatchesTheCLISnapshot(t *testing.T) {
	s := load(t, filepath.Join("testdata", "snapshots", "lab.yaml"))
	r := run(t, s, runner.Options{Target: lab(t)})
	if err := r.Err(); err != nil || r.Counts.Passed != 1 {
		t.Fatalf("%v\n%s", err, human(t, r))
	}
}
