package lspdevtest

import (
	"fmt"
	"testing"

	appcheck "github.com/phillarmonic/lspdev/internal/app/check"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/metamodel/data"
)

// CheckResult is how a Check went.
type CheckResult struct {
	Violations []Violation
}

// Violation is one conformance rule a server broke.
type Violation struct {
	Rule     string
	Severity string
	Message  string
	Method   string
	// Citation links the section of the specification the rule enforces.
	Citation string
	Client   string
	Spec     string
}

// Check runs lspdev check against the server: it opens the workspace's
// files, probes every feature the server advertises, and judges every
// message against the conformance rules. Each client profile and LSP
// version is a subtest, failed by each violation at or above WithFailOn.
// Check needs Command, InProcess, or TCP.
func Check(t *testing.T, opts ...Option) *CheckResult {
	t.Helper()
	c, err := newConfig(opts)
	if err != nil {
		t.Fatal(err)
	}
	if c.target == nil {
		t.Fatal("lspdevtest: Check needs Command, InProcess, or TCP")
	}
	failOn := engine.Severity(c.failOn)
	switch failOn {
	case engine.SeverityError, engine.SeverityWarning, engine.SeverityInfo:
	default:
		t.Fatalf("lspdevtest: WithFailOn(%q): use error, warning, or info", c.failOn)
	}
	specs, clients := c.specs, c.clients
	if len(specs) == 0 {
		specs = []string{data.DefaultVersion}
	}
	if len(clients) == 0 {
		clients = []string{clientprofile.Default}
	}
	cells, err := clientprofile.Matrix(clients, specs)
	if err != nil {
		t.Fatalf("lspdevtest: %v", err)
	}
	res, err := appcheck.Run(t.Context(), *c.target, cells, appcheck.Options{Workspace: c.workspace, FailOn: failOn})
	if res == nil {
		t.Fatalf("lspdevtest: %v", err)
	}
	out := &CheckResult{}
	for _, cell := range res.Cells {
		t.Run(cell.Client+"@"+cell.Spec, func(t *testing.T) {
			if cell.Error != "" {
				t.Errorf("the session ended early: %s", cell.Error)
			}
			for _, v := range cell.Report.Violations {
				out.Violations = append(out.Violations, Violation{
					Rule: v.Rule, Severity: string(v.Severity), Message: v.Message, Method: v.Method,
					Citation: v.Citation, Client: cell.Client, Spec: cell.Spec,
				})
				if rank(v.Severity) >= rank(failOn) {
					t.Error(describe(v))
				}
			}
		})
	}
	return out
}

func describe(v engine.Violation) string {
	s := fmt.Sprintf("%s %s", v.Severity, v.Rule)
	if v.Method != "" {
		s += " " + v.Method
	}
	s += ": " + v.Message
	if v.Citation != "" {
		s += "\n  " + v.Citation
	}
	return s
}

func rank(s engine.Severity) int {
	switch s {
	case engine.SeverityError:
		return 3
	case engine.SeverityWarning:
		return 2
	case engine.SeverityInfo:
		return 1
	}
	return 0
}
