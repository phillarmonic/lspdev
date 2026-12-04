package check_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/check"
	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/probe"
	"github.com/phillarmonic/lspdev/internal/testkit"
)

const labWorkspace = "../../../testdata/check/lab"

func run(t *testing.T, cells []clientprofile.Cell, opts check.Options, faults ...string) (*check.Result, error) {
	t.Helper()
	argv := []string{testkit.LabLSP(t)}
	for _, f := range faults {
		argv = append(argv, "--fault", f)
	}
	opts.Workspace = labWorkspace
	return check.Run(t.Context(), session.Target{Argv: argv}, cells, opts)
}

// TestSARIFGivesEveryCellItsOwnCategory pins the code-scanning category. A log
// with several runs uploads only when no two runs share an automationDetails
// id, so each cell must name itself.
func TestSARIFGivesEveryCellItsOwnCategory(t *testing.T) {
	r := &check.Result{Cells: []*check.Cell{
		{Client: "vscode", Spec: "3.17", Report: &engine.Report{}},
		{Client: "vscode", Spec: "3.18", Report: &engine.Report{}},
		{Client: "minimal", Spec: "3.17", Report: &engine.Report{}},
	}}
	log := r.SARIF("0.0.0")
	if len(log.Runs) != len(r.Cells) {
		t.Fatalf("%d runs for %d cells", len(log.Runs), len(r.Cells))
	}
	seen := map[string]bool{}
	for i, run := range log.Runs {
		if run.AutomationDetails == nil {
			t.Fatalf("run %d has no category", i)
		}
		id := run.AutomationDetails.ID
		if want := "lspdev/" + r.Cells[i].Client + "/" + r.Cells[i].Spec; id != want {
			t.Errorf("run %d category = %q, want %q", i, id, want)
		}
		if seen[id] {
			t.Errorf("category %q repeats", id)
		}
		seen[id] = true
	}
}

func TestCleanLabExercisesEveryAdvertisedCapability(t *testing.T) {
	cells, err := clientprofile.Matrix([]string{"vscode", "minimal"}, []string{"all"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := run(t, cells, check.Options{FailOn: engine.SeverityInfo})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Cells) != 4 {
		t.Fatalf("%d cells, want 4", len(r.Cells))
	}
	for _, c := range r.Cells {
		if n := len(c.Report.Violations); n > 0 || c.Error != "" {
			t.Errorf("%s@%s: %d violations, error %q: %+v", c.Client, c.Spec, n, c.Error, c.Report.Violations)
		}
		if len(c.Coverage) < 15 {
			t.Errorf("%s@%s: only %d capabilities listed", c.Client, c.Spec, len(c.Coverage))
		}
		for _, u := range c.Coverage {
			// The lab offers its command only to clients that apply edits.
			if u.Status != probe.Exercised && (c.Client != "minimal" || u.Method != "workspace/executeCommand") {
				t.Errorf("%s@%s: %s (%s) %s: %s", c.Client, c.Spec, u.Method, u.Capability, u.Status, u.Reason)
			}
		}
		if len(c.Files) != 2 || c.Requests == 0 {
			t.Errorf("%s@%s: %d files, %d requests", c.Client, c.Spec, len(c.Files), c.Requests)
		}
		applied := slices.ContainsFunc(c.Actions, func(a check.Action) bool { return a.Applied && len(a.Changed) == 1 })
		if !applied || slices.ContainsFunc(c.Actions, func(a check.Action) bool { return !a.Applied }) {
			t.Errorf("%s@%s: code actions %+v", c.Client, c.Spec, c.Actions)
		}
	}
}

// faultRules maps every lab fault check can provoke to the rule it
// breaks, and the client profile that provokes it.
var faultRules = map[string]struct{ rule, client string }{
	"base.answer-dollar-request":            {"LSP-BASE-007", "vscode"},
	"base.duplicate-response":               {"LSP-BASE-004", "vscode"},
	"base.ignore-cancelled":                 {"LSP-BASE-009", "vscode"},
	"base.lf-headers":                       {"LSP-BASE-002", "vscode"},
	"base.no-response":                      {"LSP-BASE-009", "vscode"},
	"base.reserved-error-code":              {"LSP-BASE-006", "vscode"},
	"base.no-result-or-error":               {"LSP-BASE-005", "vscode"},
	"base.result-and-error":                 {"LSP-BASE-005", "vscode"},
	"base.spurious-request-cancelled":       {"LSP-BASE-008", "vscode"},
	"base.wrong-jsonrpc-version":            {"LSP-BASE-001", "vscode"},
	"capability.hover-method-not-found":     {"LSP-CAP-001", "vscode"},
	"capability.markdown-hover":             {"LSP-CAP-005", "minimal"},
	"capability.snippet-without-support":    {"LSP-CAP-004", "minimal"},
	"capability.token-outside-legend":       {"LSP-CAP-007", "vscode"},
	"capability.unlisted-command":           {"LSP-CAP-008", "vscode"},
	"capability.unoffered-encoding":         {"LSP-CAP-006", "vscode"},
	"capability.unoffered-progress":         {"LSP-CAP-002", "minimal"},
	"capability.unoffered-registration":     {"LSP-CAP-003", "minimal"},
	"hover.byte-columns":                    {"LSP-SEM-008", "vscode"},
	"hover.missing-contents":                {"LSP-SHAPE-004", "vscode"},
	"lifecycle.malformed-initialize-result": {"LSP-SHAPE-004", "vscode"},
	"lifecycle.notify-during-initialize":    {"LSP-LIFE-002", "vscode"},
	"semantic.completion-edit-elsewhere":    {"LSP-SEM-006", "vscode"},
	"semantic.diagnostic-out-of-bounds":     {"LSP-SEM-001", "vscode"},
	"semantic.diagnostics-after-close":      {"LSP-SEM-002", "vscode"},
	"semantic.folding-past-end":             {"LSP-SEM-010", "vscode"},
	"semantic.future-diagnostic-version":    {"LSP-SEM-003", "vscode"},
	"semantic.hover-range-elsewhere":        {"LSP-SEM-008", "vscode"},
	"semantic.overlapping-quickfix":         {"LSP-SEM-004", "vscode"},
	"semantic.position-inside-surrogate":    {"LSP-SEM-001", "vscode"},
	"semantic.selection-outside-range":      {"LSP-SEM-007", "vscode"},
	"semantic.stale-edit-version":           {"LSP-SEM-005", "vscode"},
	"semantic.token-data-truncated":         {"LSP-SEM-009", "vscode"},
	"shape.diagnostic-error-data":           {"LSP-SHAPE-005", "vscode"},
	"shape.hover-contents-number":           {"LSP-SHAPE-004", "vscode"},
	"shape.hover-extra-member":              {"LSP-SHAPE-006", "vscode"},
	"shape.hover-string-range":              {"LSP-SHAPE-004", "vscode"},
	"shape.log-message-type":                {"LSP-SHAPE-003", "vscode"},
	"shape.null-completion-resolve":         {"LSP-SHAPE-004", "vscode"},
	"shape.unknown-method":                  {"LSP-SHAPE-001", "vscode"},
	"shape.wrong-direction":                 {"LSP-SHAPE-002", "vscode"},
}

// unprovoked are the faults only a client that breaks the lifecycle on
// purpose can see. check is a well-behaved client, so it never does; the
// lifecycle rule tests provoke them instead.
var unprovoked = map[string]string{
	"lifecycle.answer-before-initialize":   "needs a request before initialize",
	"lifecycle.answer-after-shutdown":      "needs a request after shutdown",
	"lifecycle.exit-zero-without-shutdown": "needs exit without shutdown",
	"interface.no-hover-provider":          "drops a capability, which is legal; snapshot and diff catch it",
	"stress.panic-on-edit":                 "a crash on one edit pattern, which lspdev fuzz finds",
	"stress.hang-on-cancel":                "a hang after a cancel, which lspdev fuzz finds",
	"slow.hover":                           "answers correctly, only late; lspdev bench catches it",
	"slow.startup":                         "answers correctly, only late; lspdev bench catches it",
}

func labFaults(t *testing.T) []string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), testkit.LabLSP(t), "--list-faults").Output() // #nosec G204 -- the test-built lab server
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for line := range strings.Lines(string(out)) {
		if name, _, ok := strings.Cut(line, "\t"); ok {
			names = append(names, name)
		}
	}
	return names
}

// Every lab fault either fails check, naming the rule it breaks, or is
// one check cannot provoke. With --fail-on info even advisory rules fail
// the run, so each fault exits 20.
func TestEveryFaultFailsTheCheck(t *testing.T) {
	for _, fault := range labFaults(t) {
		want, ok := faultRules[fault]
		if !ok {
			if _, skip := unprovoked[fault]; !skip {
				t.Errorf("lab fault %s is in neither faultRules nor unprovoked", fault)
			}
			continue
		}
		t.Run(fault, func(t *testing.T) {
			t.Parallel()
			cells := []clientprofile.Cell{{Profile: want.client, Spec: "3.17"}}
			r, err := run(t, cells, check.Options{FailOn: engine.SeverityInfo, RequestTimeout: 300 * time.Millisecond}, fault)
			if code := errclass.ExitCode(err); code != errclass.ExitProtocol {
				t.Fatalf("exit %d (%v), want %d", code, err, errclass.ExitProtocol)
			}
			if !slices.ContainsFunc(r.Cells[0].Report.Violations, func(v engine.Violation) bool { return v.Rule == want.rule }) {
				t.Fatalf("no %s among %+v", want.rule, r.Cells[0].Report.Violations)
			}
		})
	}
}

func TestFailOnErrorIgnoresAdvice(t *testing.T) {
	cells := []clientprofile.Cell{{Profile: "vscode", Spec: "3.17"}}
	r, err := run(t, cells, check.Options{}, "semantic.hover-range-elsewhere")
	if err != nil || r.Counts.Info == 0 {
		t.Fatalf("err %v, counts %+v: an info violation must not fail the default check", err, r.Counts)
	}
}

func TestUnreachableServerIsAConnectionError(t *testing.T) {
	cells := []clientprofile.Cell{{Profile: "vscode", Spec: "3.17"}}
	r, err := check.Run(t.Context(), session.Target{Argv: []string{t.TempDir() + "/missing"}}, cells, check.Options{Workspace: labWorkspace})
	if code := errclass.ExitCode(err); code != errclass.ExitConnection || r.Cells[0].Error == "" {
		t.Fatalf("exit %d (%v), cell %+v", code, err, r.Cells[0])
	}
}
