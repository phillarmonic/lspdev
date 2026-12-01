package coverage

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// Filter keeps the requirements at the given levels. Tallies keep every
// level, so the summary stays whole.
func (r *Report) Filter(levels []string) *Report {
	out := &Report{Versions: make([]Version, len(r.Versions))}
	for i, v := range r.Versions {
		v.Requirements = slices.DeleteFunc(slices.Clone(v.Requirements), func(req Requirement) bool {
			return !slices.Contains(levels, req.Level)
		})
		out.Versions[i] = v
	}
	return out
}

// Human writes each version's tallies, then its covered requirements
// with their rules and its uncovered ones with their text. With summary
// set, only the tallies.
//
//	LSP 3.17: 227 requirements
//	  MUST    7/50 covered
//	  ...
func Human(w io.Writer, r *Report, summary bool) error {
	var b strings.Builder
	for i, v := range r.Versions {
		if i > 0 {
			b.WriteString("\n")
		}
		total := 0
		for _, t := range v.Tallies {
			total += t.Total
		}
		fmt.Fprintf(&b, "LSP %s: %d requirements\n", v.Version, total)
		for _, t := range v.Tallies {
			fmt.Fprintf(&b, "  %-7s %d/%d covered\n", t.Level, t.Covered, t.Total)
		}
		if summary {
			continue
		}
		var covered, uncovered []Requirement
		for _, req := range v.Requirements {
			if len(req.Rules) > 0 {
				covered = append(covered, req)
			} else {
				uncovered = append(uncovered, req)
			}
		}
		if len(covered) > 0 {
			b.WriteString("  covered:\n")
			for _, req := range covered {
				fmt.Fprintf(&b, "    %-48s %s\n", req.ID, strings.Join(req.Rules, ", "))
			}
		}
		if len(uncovered) > 0 {
			b.WriteString("  uncovered:\n")
			for _, req := range uncovered {
				fmt.Fprintf(&b, "    %-48s %s\n", req.ID, excerpt(req.Text, 72))
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// HumanComparison writes what changed against a baseline.
func HumanComparison(w io.Writer, c Comparison) error {
	var b strings.Builder
	for _, id := range c.Lost {
		fmt.Fprintf(&b, "lost    %s\n", id)
	}
	for _, id := range c.Gained {
		fmt.Fprintf(&b, "gained  %s\n", id)
	}
	fmt.Fprintf(&b, "baseline: %d lost, %d gained", len(c.Lost), len(c.Gained))
	if len(c.Gained) > 0 && len(c.Lost) == 0 {
		b.WriteString("; record the gain with --write-baseline")
	}
	b.WriteString("\n")
	_, err := io.WriteString(w, b.String())
	return err
}

func excerpt(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
