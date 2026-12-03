package runner

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// Human writes a run for a terminal:
//
//	lab sync (testdata/scenarios/valid/lab-sync.yaml): 5 cases × 4 cells = 20 runs
//	  PASS  open and read diagnostics [vscode@3.17] 41ms
//	  FAIL  hover [minimal@3.18] 12ms
//	        step 2 (request): 1 assertion(s) failed
//	          equals $.contents.kind: values differ
//	            ...
//	        conformance error LSP-SEM-001 textDocument/publishDiagnostics: ...
//	  SKIP  inlay hints [vscode@3.17]: no inlay hints yet
//
//	3 cases: 1 passed, 1 failed, 1 skipped
func (r *Result) Human(w io.Writer) error {
	var b strings.Builder
	for i, s := range r.Suites {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s (%s)%s\n", s.Name, s.File, s.matrix())
		writeCases(&b, s.Cases)
	}
	fmt.Fprintf(&b, "\n%s\n", r.Counts.summary())
	_, err := io.WriteString(w, b.String())
	return err
}

// matrix says how many cases the run had and how many cells each ran in,
// so the size of a matrix is visible in the report.
func (s *Suite) matrix() string {
	var clients, specs []string
	names := map[string]bool{}
	for _, c := range s.Cases {
		names[c.Name] = true
		clients, specs = addOnce(clients, c.Client), addOnce(specs, c.Spec)
	}
	runs := len(clients) * len(specs)
	if runs <= 1 {
		return ""
	}
	noun := "cases"
	if len(names) == 1 {
		noun = "case"
	}
	return fmt.Sprintf(": %d %s × %d cells = %d runs", len(names), noun, runs, len(s.Cases))
}

func addOnce(list []string, v string) []string {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

// writeCases prints every case, and prints a run of cases that errored the
// same way once, with a count, so one broken server does not fill the
// report with the same line.
func writeCases(b *strings.Builder, cases []*Case) {
	for i := 0; i < len(cases); i++ {
		writeCase(b, cases[i])
		same := 0
		for cases[i].Status == Errored && i+same+1 < len(cases) && sameError(cases[i+same+1], cases[i]) {
			same++
		}
		if same > 0 {
			fmt.Fprintf(b, "        ... and %d more cases with the same error\n", same)
			i += same
		}
	}
}

func sameError(a, b *Case) bool {
	return a.Status == Errored && b.Status == Errored && a.Reason == b.Reason
}

var labels = map[Status]string{Passed: "PASS", Failed: "FAIL", Errored: "ERROR", Skipped: "SKIP"}

func writeCase(b *strings.Builder, c *Case) {
	fmt.Fprintf(b, "  %-5s %s [%s@%s]", labels[c.Status], c.Name, c.Client, c.Spec)
	if c.Status == Skipped {
		fmt.Fprintf(b, ": %s\n", c.Reason)
		return
	}
	fmt.Fprintf(b, " %s\n", time.Duration(c.Duration).Round(time.Millisecond))
	if c.Status == Passed {
		return
	}
	const indent = "        "
	for _, st := range c.Steps {
		if st.Status == Passed {
			continue
		}
		fmt.Fprintf(b, "%sstep %d (%s)", indent, st.Index+1, st.Op)
		if st.ID != "" {
			fmt.Fprintf(b, " %s", st.ID)
		}
		if st.Error != "" {
			fmt.Fprintf(b, ": %s", st.Error)
		}
		b.WriteString("\n")
		for _, a := range st.Assertions {
			if !a.Passed {
				writeIndented(b, indent+"  ", a.String())
			}
		}
	}
	for _, v := range c.Violations {
		fmt.Fprintf(b, "%sconformance %s %s %s: %s\n", indent, v.Severity, v.Rule, v.Method, v.Message)
		fmt.Fprintf(b, "%s  %s\n", indent, v.Citation)
	}
	if c.Status == Errored || len(c.Steps) == 0 {
		writeIndented(b, indent, c.Reason)
	}
}

// CaseText writes one case as Human does.
func CaseText(w io.Writer, c *Case) error {
	var b strings.Builder
	writeCase(&b, c)
	_, err := io.WriteString(w, b.String())
	return err
}

func writeIndented(b *strings.Builder, indent, text string) {
	for line := range strings.Lines(strings.TrimRight(text, "\n")) {
		b.WriteString(indent + strings.TrimRight(line, "\n") + "\n")
	}
}

// summary is the closing line: "3 cases: 1 passed, 1 failed, 1 skipped".
func (c Counts) summary() string {
	parts := []string{fmt.Sprintf("%d passed", c.Passed)}
	for _, p := range []struct {
		word string
		n    int
	}{{"failed", c.Failed}, {"errored", c.Errored}, {"skipped", c.Skipped}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.word))
		}
	}
	noun := "cases"
	if c.Total() == 1 {
		noun = "case"
	}
	return fmt.Sprintf("%d %s: %s", c.Total(), noun, strings.Join(parts, ", "))
}
