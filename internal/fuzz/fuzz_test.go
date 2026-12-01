package fuzz_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	apptest "github.com/phillarmonic/lspdev/internal/app/test"
	"github.com/phillarmonic/lspdev/internal/fuzz"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/scenario/suitefile"
	"github.com/phillarmonic/lspdev/internal/testkit"
)

var lab = fuzz.GenOptions{Ext: "lab"}

func TestSameSeedSameOps(t *testing.T) {
	a := fuzz.Generate(42, 500, lab)
	b := fuzz.Generate(42, 500, lab)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("the same seed gave different sessions")
	}
	if reflect.DeepEqual(a, fuzz.Generate(43, 500, lab)) {
		t.Fatal("another seed gave the same session")
	}
	kinds := map[fuzz.Kind]int{}
	stale, cancels := 0, 0
	for _, op := range a {
		kinds[op.Kind]++
		if op.Stale {
			stale++
		}
		if op.Cancel {
			cancels++
		}
	}
	for _, k := range []fuzz.Kind{fuzz.Open, fuzz.Change, fuzz.Close, fuzz.Request, fuzz.Storm} {
		if kinds[k] == 0 {
			t.Errorf("no %s in 500 operations: %v", k, kinds)
		}
	}
	if stale == 0 || cancels == 0 {
		t.Errorf("%d stale requests, %d cancelled ones", stale, cancels)
	}
}

func target(t *testing.T, faults ...string) session.Target {
	t.Helper()
	return session.Target{Argv: testkit.LabSpec(t, faults...).Argv, Spec: "3.17", Client: "vscode"}
}

// TestFindsAndShrinksThePanic fuzzes the lab with its edit panic under
// the default budget, and checks the shrunk session is a suite that
// fails against that lab and passes against a well-behaved one.
func TestFindsAndShrinksThePanic(t *testing.T) {
	t.Parallel()
	rep, err := fuzz.Run(t.Context(), target(t, "stress.panic-on-edit"), fuzz.Options{Seed: 1, Gen: lab})
	if err != nil {
		t.Fatal(err)
	}
	f := rep.Finding
	if f == nil || f.Kind != fuzz.Crash || !strings.Contains(f.Detail, "stress.panic-on-edit") {
		t.Fatalf("finding %s", describe(f))
	}
	// An open and the edit that panics are all it takes.
	if len(f.Ops) != 2 || f.Ops[0].Kind != fuzz.Open || f.Ops[1].Kind != fuzz.Change || !strings.Contains(f.Ops[1].Text, "~") {
		t.Fatalf("shrunk to %s", kinds(f.Ops))
	}
	// The run that found it finds it again from its seed alone.
	again, err := fuzz.Run(t.Context(), target(t, "stress.panic-on-edit"), fuzz.Options{Seed: f.Seed, Runs: 1, Gen: lab})
	if err != nil || again.Finding == nil || again.Finding.Found != f.Found {
		t.Fatalf("rerun %+v, %v", again.Finding, err)
	}
	suite := writeSuite(t, f, "stress.panic-on-edit")
	if r, _ := apptest.Run(t.Context(), []string{suite}, runner.Options{}); passed(r) {
		t.Fatal("the reproducer passes against the faulted lab")
	}
	clean := writeSuite(t, f)
	if r, err := apptest.Run(t.Context(), []string{clean}, runner.Options{}); err != nil || !passed(r) {
		t.Fatalf("the reproducer fails against a clean lab: %v", err)
	}
}

func writeSuite(t *testing.T, f *fuzz.Finding, faults ...string) string {
	t.Helper()
	b, err := fuzz.Reproducer(f, fuzz.SuiteOptions{
		Target:     suitefile.Map{{K: "command", V: suitefile.Flow(testkit.LabSpec(t, faults...).Argv)}},
		Spec:       "3.17",
		Client:     "vscode",
		LanguageID: "lab",
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "repro.yaml")
	if err = os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func passed(r *runner.Result) bool {
	if r == nil || len(r.Suites) != 1 || len(r.Suites[0].Cases) != 1 {
		return false
	}
	return r.Suites[0].Cases[0].Status == runner.Passed
}

func TestFindsTheHangOnCancel(t *testing.T) {
	t.Parallel()
	rep, err := fuzz.Run(t.Context(), target(t, "stress.hang-on-cancel"), fuzz.Options{
		Seed: 7, Gen: lab, Deadline: 300 * time.Millisecond, ShrinkRuns: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	f := rep.Finding
	if f == nil || f.Kind != fuzz.Hang {
		t.Fatalf("finding %s", describe(f))
	}
	if len(f.Ops) > 4 {
		t.Errorf("shrunk to %s", kinds(f.Ops))
	}
}

func TestCleanLabHasNoFinding(t *testing.T) {
	t.Parallel()
	rep, err := fuzz.Run(t.Context(), target(t), fuzz.Options{Seed: 3, Runs: 3, Gen: lab})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Finding != nil || rep.Runs != 3 || rep.Ops != 3*fuzz.DefaultOps {
		t.Fatalf("report %+v, finding %s", rep, describe(rep.Finding))
	}
}

func describe(f *fuzz.Finding) string {
	if f == nil {
		return "none"
	}
	return f.Kind + " " + f.Rule + ": " + f.Detail + " after " + kinds(f.Ops)
}

// kinds lists operations without their text, which can be huge.
func kinds(ops []fuzz.Op) string {
	var b strings.Builder
	for _, op := range ops {
		b.WriteString(string(op.Kind) + " " + op.Doc + " " + op.Method + "; ")
	}
	return b.String()
}
