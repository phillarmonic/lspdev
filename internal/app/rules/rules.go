// Package rules lists the conformance rules lspdev enforces, with the
// specification sections and requirements they cite.
package rules

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

// All selects every LSP version.
const All = "all"

// Entry is one rule as the rules command prints it.
type Entry struct {
	ID           string          `json:"id"`
	Title        string          `json:"title"`
	Severity     engine.Severity `json:"severity"`
	Versions     []string        `json:"versions"`
	Section      string          `json:"section"`
	Citation     string          `json:"citation"`
	Requirements []string        `json:"requirements"`
}

// Listing is the rules command's result.
type Listing struct {
	Spec  string  `json:"spec"`
	Rules []Entry `json:"rules"`
}

// List returns the rules in reg that apply to version, or every rule for
// All. A citation points at the listed version's spec, or at the newest
// version the rule applies to when listing all.
func List(reg *engine.Registry, version string) (*Listing, error) {
	filter := version
	if version == All {
		filter = ""
	} else if !slices.Contains(engine.Versions, version) {
		return nil, errclass.Usage{Msg: fmt.Sprintf("--spec %q: use %s, or %s", version, strings.Join(engine.Versions, ", "), All)}
	}
	out := &Listing{Spec: version, Rules: []Entry{}}
	for _, m := range reg.Metas(filter) {
		cite := version
		if cite == All {
			cite = slices.Max(m.Versions)
		}
		e := Entry{ID: m.ID, Title: m.Title, Severity: m.Severity, Versions: m.Versions, Section: m.Section, Citation: m.Citation(cite), Requirements: []string{}}
		for _, id := range m.Requirements {
			if version == All || strings.HasPrefix(id, version+"/") {
				e.Requirements = append(e.Requirements, id)
			}
		}
		out.Rules = append(out.Rules, e)
	}
	return out, nil
}

// Human writes one block per rule:
//
//	LSP-LIFE-001  error    3.17 3.18  Title
//	  https://...#shutdown
//	  3.17/shutdown/MUST_NOT-001
func Human(w io.Writer, l *Listing) error {
	var b strings.Builder
	if len(l.Rules) == 0 {
		fmt.Fprintf(&b, "no conformance rules for LSP %s\n", l.Spec)
	}
	for _, r := range l.Rules {
		fmt.Fprintf(&b, "%-13s %-8s %-10s %s\n  %s\n", r.ID, r.Severity, strings.Join(r.Versions, " "), r.Title, r.Citation)
		for _, id := range r.Requirements {
			fmt.Fprintf(&b, "  %s\n", id)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
