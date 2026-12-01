// Package diff compares a baseline snapshot with another snapshot or a
// live server, applies the fail policy, and reports.
package diff

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/phillarmonic/lspdev/internal/diff"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/snapshot"
)

// Report is what diff prints.
type Report struct {
	Base string `json:"base"`
	Head string `json:"head"`
	diff.Outcome
}

// Run compares base with head and returns the report with the error its
// verdict calls for: an Incomplete when a snapshot was incomplete, else
// an InterfaceChange when a change reaches the policy's fail_on.
func Run(baseName string, base *snapshot.Snapshot, headName string, head *snapshot.Snapshot, opts diff.Options, p diff.Policy) (*Report, error) {
	r := &Report{Base: baseName, Head: headName, Outcome: p.Apply(diff.Compare(base, head, opts))}
	// An incomplete snapshot may lack registrations the server made late,
	// so no change it shows can be trusted: the comparison is incomplete,
	// whatever the changes say.
	switch {
	case r.Verdict == diff.Indeterminate:
		return r, errclass.Incomplete{Err: errors.New("a snapshot is incomplete, so the interfaces cannot be proven equal")}
	case len(r.Failing) > 0:
		return r, errclass.InterfaceChange{Err: fmt.Errorf("%d interface %s at or above %s", len(r.Failing), plural(len(r.Failing)), failOn(p))}
	}
	return r, nil
}

func failOn(p diff.Policy) diff.Severity {
	if p.FailOn == "" {
		return diff.Additive
	}
	return p.FailOn
}

func plural(n int) string {
	if n == 1 {
		return "change"
	}
	return "changes"
}

// Human writes the report as text: one line per change, failing ones
// marked.
func Human(w io.Writer, r *Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s -> %s: %s\n", r.Base, r.Head, r.Verdict)
	failing := map[string]bool{}
	for _, it := range r.Failing {
		failing[it.Path+string(it.Category)] = true
	}
	for _, it := range r.Items {
		mark := " "
		if failing[it.Path+string(it.Category)] {
			mark = "!"
		}
		fmt.Fprintf(&b, "%s %-9s %-8s %s", mark, it.Severity, it.Category, it.Path)
		if v := values(it); v != "" {
			b.WriteString("  " + v)
		}
		b.WriteString("\n    " + it.Rationale + "\n")
	}
	for _, it := range r.Ignored {
		fmt.Fprintf(&b, "  ignored   %-8s %s\n", it.Category, it.Path)
	}
	fmt.Fprintf(&b, "%d %s, %d failing, %d ignored\n", len(r.Items), plural(len(r.Items)), len(r.Failing), len(r.Ignored))
	_, err := io.WriteString(w, b.String())
	return err
}

func values(it diff.Item) string {
	switch {
	case it.Before != nil && it.After != nil:
		return snapshot.Key(it.Before) + " -> " + snapshot.Key(it.After)
	case it.Before != nil:
		return "was " + snapshot.Key(it.Before)
	case it.After != nil:
		return "now " + snapshot.Key(it.After)
	}
	return ""
}
