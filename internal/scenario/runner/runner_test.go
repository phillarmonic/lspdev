package runner_test

import (
	"bytes"
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/app/session"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all" // register every rule family
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
	"github.com/phillarmonic/lspdev/internal/testkit"
)

func lab(t *testing.T, faults ...string) *session.Target {
	t.Helper()
	argv := []string{testkit.LabLSP(t)}
	for _, f := range faults {
		argv = append(argv, "--fault", f)
	}
	return &session.Target{Argv: argv}
}

func load(t *testing.T, file string) *schema.Suite {
	t.Helper()
	s, err := schema.LoadFile(filepath.Join(testkit.ModuleRoot(), file))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func run(t *testing.T, s *schema.Suite, opts runner.Options) *runner.Result {
	t.Helper()
	out, err := runner.Run(context.Background(), s, "suite.yaml", opts)
	if err != nil {
		t.Fatal(err)
	}
	var r runner.Result
	r.Add(out)
	return &r
}

func human(t *testing.T, r *runner.Result) string {
	t.Helper()
	var b bytes.Buffer
	if err := r.Human(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestLabSyncSuitePassesAcrossTheMatrix(t *testing.T) {
	s := load(t, "testdata/scenarios/valid/lab-sync.yaml")
	r := run(t, s, runner.Options{Target: lab(t)})
	out := human(t, r)
	if err := r.Err(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// Four cells, four runnable cases and one skipped in each.
	if want := (runner.Counts{Passed: 16, Skipped: 4}); r.Counts != want {
		t.Errorf("counts %+v, want %+v\n%s", r.Counts, want, out)
	}
	cells := map[string]bool{}
	for _, c := range r.Suites[0].Cases {
		cells[c.Client+"@"+c.Spec] = true
	}
	for _, cell := range []string{"minimal@3.17", "minimal@3.18", "vscode@3.17", "vscode@3.18"} {
		if !cells[cell] {
			t.Errorf("no case ran as %s", cell)
		}
	}
}

func TestConformanceErrorFailsTheCase(t *testing.T) {
	s := load(t, "testdata/scenarios/valid/lab-sync.yaml")
	r := run(t, s, runner.Options{Target: lab(t, "semantic.diagnostic-out-of-bounds"), Clients: []string{"vscode"}, Specs: []string{"3.17"}})
	out := human(t, r)
	err := r.Err()
	if errclass.ExitCode(err) != errclass.ExitAssertion && errclass.ExitCode(err) != errclass.ExitProtocol {
		t.Fatalf("exit %d: %v\n%s", errclass.ExitCode(err), err, out)
	}
	var closing *runner.Case
	for _, c := range r.Suites[0].Cases {
		if c.Name == "save and close" {
			closing = c
		}
	}
	if closing == nil || closing.Status != runner.Failed || len(closing.Violations) == 0 || closing.Violations[0].Rule != "LSP-SEM-001" {
		t.Fatalf("the out-of-bounds diagnostic does not fail the case with its rule:\n%s", out)
	}
	if !strings.Contains(closing.Reason, "LSP-SEM-001") || !strings.Contains(out, "conformance error LSP-SEM-001") {
		t.Errorf("the report does not name the rule:\n%s", out)
	}
}

func TestFailOnNeverAndAllow(t *testing.T) {
	s := load(t, "testdata/scenarios/valid/lab-sync.yaml")
	opts := runner.Options{Target: lab(t, "semantic.diagnostic-out-of-bounds"), Clients: []string{"vscode"}, Specs: []string{"3.17"}, FailOn: "never"}
	opts.Run = nil
	r := run(t, s, opts)
	for _, c := range r.Suites[0].Cases {
		if c.Name == "save and close" && (c.Status != runner.Passed || c.Conformance.Error == 0) {
			t.Errorf("fail_on never: %s %s, %+v", c.Status, c.Reason, c.Conformance)
		}
	}
	s.Conformance.Allow = []string{"LSP-SEM-001"}
	opts.FailOn = ""
	r = run(t, s, opts)
	for _, c := range r.Suites[0].Cases {
		if c.Name == "save and close" && (c.Status != runner.Passed || c.Suppressed == 0) {
			t.Errorf("allow: %s %s, suppressed %d", c.Status, c.Reason, c.Suppressed)
		}
	}
}

func mustRun(expr string) *regexp.Regexp { return regexp.MustCompile(expr) }
