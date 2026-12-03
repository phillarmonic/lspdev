package test_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/app/session"
	apptest "github.com/phillarmonic/lspdev/internal/app/test"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all" // register every rule family
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/testkit"
)

func scenarios(parts ...string) string {
	return filepath.Join(append([]string{testkit.ModuleRoot(), "testdata", "scenarios"}, parts...)...)
}

func TestExpand(t *testing.T) {
	files, err := apptest.Expand([]string{scenarios("valid")})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	if got := strings.Join(names, " "); !strings.Contains(got, "lab-sync.yaml lab.yaml minimal.yaml workspace.json") {
		t.Errorf("expanded to %s", got)
	}
	for _, args := range [][]string{nil, {scenarios("nope.yaml")}, {scenarios("valid", "workspace")}} {
		if _, err := apptest.Expand(args); errclass.ExitCode(err) != errclass.ExitUsage {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// A snapshot kept beside the suites is not a suite: a directory load skips
// it, and naming it says what it is.
func TestExpandSkipsASnapshotBesideTheSuites(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "baseline.json"), []byte("{\"schema_version\": 1, \"capabilities\": {}}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "suite.yaml"), []byte("name: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := apptest.Expand([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || filepath.Base(files[0]) != "suite.yaml" {
		t.Fatalf("expanded to %v", files)
	}
	_, err = apptest.Run(context.Background(), []string{filepath.Join(dir, "baseline.json")}, runner.Options{})
	if err == nil || !strings.Contains(err.Error(), "server snapshot") {
		t.Fatalf("naming a snapshot: %v", err)
	}
}

// TestValidSuitesPassAcrossTheMatrix runs the runnable suites as minimal
// and vscode, under 3.17 and 3.18.
func TestValidSuitesPassAcrossTheMatrix(t *testing.T) {
	opts := runner.Options{
		Target:  &session.Target{Argv: []string{testkit.LabLSP(t)}},
		Clients: []string{"minimal", "vscode"},
		Specs:   []string{"3.17", "3.18"},
	}
	r, err := apptest.Run(context.Background(), []string{scenarios("valid", "lab-sync.yaml")}, opts)
	if err != nil {
		var b bytes.Buffer
		_ = r.Human(&b)
		t.Fatalf("%v\n%s", err, b.String())
	}
	if r.Counts.Passed != 16 || r.Counts.Failed+r.Counts.Errored != 0 {
		t.Errorf("counts %+v", r.Counts)
	}
	var b bytes.Buffer
	if err := apptest.JUnit(r).Write(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<testsuites name="lspdev" tests="20" failures="0" errors="0" skipped="4"`, `name="raw requests and captures [vscode@3.18]" classname="lab sync"`, `<skipped message="shows how a case is skipped">`} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("JUnit lacks %s:\n%s", want, b.String())
		}
	}
}

func TestInvalidSuiteStopsTheRunBeforeAnyServer(t *testing.T) {
	r, err := apptest.Run(context.Background(), []string{scenarios("valid", "lab-sync.yaml"), scenarios("invalid", "steps.yaml")}, runner.Options{
		Target: &session.Target{Argv: []string{"/nonexistent/server"}},
	})
	if r != nil || errclass.ExitCode(err) != errclass.ExitUsage || !strings.Contains(err.Error(), "steps.yaml") {
		t.Fatalf("%v, %v", r, err)
	}
}

func TestJUnitTypesFailures(t *testing.T) {
	r := &runner.Result{}
	r.Add(&runner.Suite{Name: "s", File: "s.yaml", Cases: []*runner.Case{
		{Name: "a", Client: "vscode", Spec: "3.17", Status: runner.Failed, Reason: "step 1 (request): 1 assertion(s) failed"},
		{Name: "b", Client: "vscode", Spec: "3.17", Status: runner.Errored, Reason: "the server closed the connection"},
	}})
	var b bytes.Buffer
	if err := apptest.JUnit(r).Write(&b); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<failure message="step 1 (request): 1 assertion(s) failed" type="assertion">`, `<error message="the server closed the connection">`} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %s:\n%s", want, b.String())
		}
	}
}
