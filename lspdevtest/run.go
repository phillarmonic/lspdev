package lspdevtest

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	apptest "github.com/phillarmonic/lspdev/internal/app/test"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all" // register every rule family
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
)

// Result is how a Run went, for tests that want more than pass or fail.
type Result struct {
	Cases   []Case
	Passed  int
	Failed  int
	Skipped int
}

// Case is one case in one client profile and LSP version.
type Case struct {
	Suite  string
	Name   string
	Client string
	Spec   string
	// Status is "passed", "failed", "error", or "skipped".
	Status string
	// Reason says in one line why the case did not pass.
	Reason string
}

// Run runs the scenario suites that pattern matches, a filepath.Glob
// pattern or a directory, and reports each case in each matrix cell as a
// subtest named suite/case/client@spec. A suite that cannot be loaded
// fails t at once.
func Run(t *testing.T, pattern string, opts ...Option) *Result {
	t.Helper()
	c, err := newConfig(opts)
	if err != nil {
		t.Fatal(err)
	}
	files, err := suites(pattern)
	if err != nil {
		t.Fatal(err)
	}
	ropts := runner.Options{Target: c.target, Specs: c.specs, Clients: c.clients, Update: c.updating()}
	res, err := apptest.Run(t.Context(), files, ropts)
	if res == nil {
		t.Fatalf("lspdevtest: %v", err)
	}
	out := &Result{}
	for _, su := range res.Suites {
		t.Run(su.Name, func(t *testing.T) {
			for _, kase := range su.Cases {
				out.add(su.Name, kase)
				t.Run(kase.Name+"/"+kase.Client+"@"+kase.Spec, func(t *testing.T) {
					report(t, kase)
				})
			}
		})
	}
	return out
}

func suites(pattern string) ([]string, error) {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("lspdevtest: %w", err)
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("lspdevtest: no suites match %s", pattern)
	}
	return apptest.Expand(matches)
}

func (r *Result) add(suite string, c *runner.Case) {
	r.Cases = append(r.Cases, Case{Suite: suite, Name: c.Name, Client: c.Client, Spec: c.Spec, Status: string(c.Status), Reason: c.Reason})
	switch c.Status {
	case runner.Passed:
		r.Passed++
	case runner.Skipped:
		r.Skipped++
	default:
		r.Failed++
	}
}

// report fails or skips t the way the case ended, with the case's text
// report: failed assertions and their diffs, and broken rules with their
// IDs and spec citations.
func report(t *testing.T, c *runner.Case) {
	t.Helper()
	switch c.Status {
	case runner.Passed:
	case runner.Skipped:
		t.Skip(c.Reason)
	default:
		var b strings.Builder
		_ = runner.CaseText(&b, c)
		t.Error(strings.TrimRight(b.String(), "\n"))
	}
}
