package inspect

import (
	"encoding/json/jsontext"
	"fmt"
	"io"
	"strings"
	"time"
)

// Human writes the report as readable text.
func Human(w io.Writer, r *Report) error {
	var b strings.Builder
	name := "(no serverInfo)"
	if r.ServerInfo != nil {
		name = strings.TrimSpace(r.ServerInfo.Name + " " + r.ServerInfo.Version)
	}
	fmt.Fprintf(&b, "Server:     %s\n", name)
	fmt.Fprintf(&b, "Client:     %s, LSP %s\n", r.ClientProfile, r.Spec)
	fmt.Fprintf(&b, "Encoding:   %s\n", r.Encoding)
	fmt.Fprintf(&b, "Timing:     connect %s, initialize %s, shutdown %s, exit %s\n",
		ms(r.Timing.Connect), ms(r.Timing.Initialize), ms(r.Timing.Shutdown), ms(r.Timing.Exit))
	if r.Exit.Known {
		fmt.Fprintf(&b, "Exit code:  %d\n", r.Exit.Code)
	}
	b.WriteString("\nCapabilities:\n")
	caps := r.Capabilities.Clone()
	if err := caps.Indent(jsontext.WithIndentPrefix("  "), jsontext.WithIndent("  ")); err != nil {
		caps = r.Capabilities
	}
	b.WriteString("  " + string(caps) + "\n")
	b.WriteString("\nRegistrations:\n")
	if len(r.Registrations) == 0 {
		b.WriteString("  none\n")
	}
	for _, reg := range r.Registrations {
		fmt.Fprintf(&b, "  %s  %s", reg.ID, reg.Method)
		if len(reg.Options) > 0 {
			fmt.Fprintf(&b, "  %s", reg.Options)
		}
		b.WriteString("\n")
	}
	if len(r.Messages) > 0 {
		b.WriteString("\nMessages:\n")
		for _, m := range r.Messages {
			fmt.Fprintf(&b, "  %s: %s\n", m.Method, m.Text)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func ms(d time.Duration) string { return d.Round(100 * time.Microsecond).String() }
