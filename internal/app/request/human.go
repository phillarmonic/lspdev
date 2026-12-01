package request

import (
	"encoding/json/jsontext"
	"fmt"
	"io"
	"strings"
)

// HumanJSON writes a raw result indented, or "null".
func HumanJSON(w io.Writer, v jsontext.Value) error {
	out := v.Clone()
	if len(out) == 0 {
		out = jsontext.Value("null")
	}
	if err := out.Indent(jsontext.WithIndent("  ")); err != nil {
		out = v
	}
	_, err := fmt.Fprintf(w, "%s\n", out)
	return err
}

// HumanHover writes the hover text, or a note that there was none.
func HumanHover(w io.Writer, h *HoverResult) error {
	text := "no hover"
	if h.Found {
		text = strings.TrimRight(h.Text, "\n")
	}
	_, err := fmt.Fprintln(w, text)
	return err
}

// HumanActions lists the actions and, after an apply, what changed.
func HumanActions(w io.Writer, r *ActionsResult) error {
	var b strings.Builder
	if len(r.Actions) == 0 {
		b.WriteString("no code actions\n")
	}
	for _, a := range r.Actions {
		var notes []string
		if a.Kind != "" {
			notes = append(notes, a.Kind)
		}
		if a.Preferred {
			notes = append(notes, "preferred")
		}
		if a.Command != "" {
			notes = append(notes, "command "+a.Command)
		}
		if a.Disabled != "" {
			notes = append(notes, "disabled: "+a.Disabled)
		}
		fmt.Fprintf(&b, "%d. %s", a.Index, a.Title)
		if len(notes) > 0 {
			fmt.Fprintf(&b, "  (%s)", strings.Join(notes, ", "))
		}
		b.WriteString("\n")
	}
	if ap := r.Applied; ap != nil {
		fmt.Fprintf(&b, "\nApplied %d. %s\n", ap.Index, ap.Title)
		if len(ap.Changes) == 0 {
			b.WriteString("No file changed.\n")
		}
		for _, ch := range ap.Changes {
			if ch.Diff != "" {
				b.WriteString("\n" + ch.Diff)
			} else {
				fmt.Fprintf(&b, "Changed %s\n", ch.Path)
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
