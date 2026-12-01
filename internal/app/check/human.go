package check

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/phillarmonic/lspdev/internal/probe"
)

// Human writes each cell's capability summary, code actions, and
// violations, then a total when the matrix has more than one cell.
//
//	Checked lablsp 0.1.0 as vscode, LSP 3.17, utf-16: 2 files, 61 requests
//	  exercised    hoverProvider        textDocument/hover    8
//	  ...
//	  code actions: 2 applied in the sandbox, 0 refused
//	37 rules, LSP 3.17: 0 errors, 0 warnings, 0 info
func Human(w io.Writer, r *Result) error {
	var b strings.Builder
	for i, c := range r.Cells {
		if i > 0 {
			b.WriteString("\n")
		}
		writeCell(&b, c)
	}
	if len(r.Cells) > 1 {
		fmt.Fprintf(&b, "\n%d cells: %d errors, %d warnings, %d info; failing on %s\n", len(r.Cells), r.Counts.Error, r.Counts.Warning, r.Counts.Info, r.FailOn)
	}
	if r.Skipped > 0 {
		fmt.Fprintf(&b, "%d more files matched but were left out by --max-files\n", r.Skipped)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeCell(b *strings.Builder, c *Cell) {
	server := "the server"
	if c.Server != nil {
		server = strings.TrimSpace(c.Server.Name + " " + c.Server.Version)
	}
	fmt.Fprintf(b, "Checked %s as %s, LSP %s", server, c.Client, c.Spec)
	if c.Encoding != "" {
		fmt.Fprintf(b, ", %s", c.Encoding)
	}
	fmt.Fprintf(b, ": %d files, %d requests", len(c.Files), c.Requests)
	if c.Timeouts > 0 {
		fmt.Fprintf(b, ", %d timed out", c.Timeouts)
	}
	b.WriteString("\n")
	if c.Error != "" {
		fmt.Fprintf(b, "  stopped: %s\n", c.Error)
	}
	tw := tabwriter.NewWriter(b, 0, 2, 2, ' ', 0)
	for _, u := range c.Coverage {
		detail := strconv.Itoa(u.Sent)
		if u.Failed > 0 {
			detail += fmt.Sprintf(" (%d failed)", u.Failed)
		}
		if u.Status != probe.Exercised {
			detail = u.Reason
		}
		_, _ = fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\n", u.Status, u.Capability, u.Method, detail)
	}
	_ = tw.Flush()
	applied, refused := 0, 0
	for _, a := range c.Actions {
		if a.Applied {
			applied++
		} else {
			refused++
		}
	}
	if len(c.Actions) > 0 {
		fmt.Fprintf(b, "  code actions: %d applied in the sandbox, %d refused\n", applied, refused)
		for _, a := range c.Actions {
			if !a.Applied {
				fmt.Fprintf(b, "    refused %q: %s\n", a.Title, a.Refused)
			}
		}
	}
	_ = c.Report.Human(b)
}
