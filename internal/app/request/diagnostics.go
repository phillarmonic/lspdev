package request

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/diagstore"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// FileDiagnostics are one file's diagnostics as lspdev received them.
type FileDiagnostics struct {
	doc         *Doc
	Path        string              `json:"path"`
	URI         string              `json:"uri"`
	Source      diagstore.Source    `json:"source"`
	ResultID    string              `json:"resultId,omitzero"`
	Diagnostics []lsp318.Diagnostic `json:"diagnostics"`
}

// Diagnostics opens every doc and collects its diagnostics: by pull
// when pull is set, otherwise by waiting for pushed diagnostics for
// version 1 of each to settle for quiet.
func Diagnostics(ctx context.Context, c *client.Client, docs []*Doc, pull bool, quiet time.Duration) ([]FileDiagnostics, error) {
	for _, d := range docs {
		if err := d.Open(ctx, c); err != nil {
			return nil, err
		}
	}
	out := make([]FileDiagnostics, 0, len(docs))
	for _, d := range docs {
		e, err := collect(ctx, c, d, pull, quiet)
		if err != nil {
			return nil, err
		}
		out = append(out, FileDiagnostics{Path: d.Path, URI: d.URI, Source: e.Source, ResultID: e.ResultID, Diagnostics: e.Diagnostics, doc: d})
	}
	return out, nil
}

func collect(ctx context.Context, c *client.Client, d *Doc, pull bool, quiet time.Duration) (diagstore.Entry, error) {
	if pull {
		e, err := c.PullDiagnostics(ctx, d.URI)
		if err != nil {
			return e, session.Classify(err, c.Link().Process())
		}
		return e, nil
	}
	one := int32(1)
	e, err := c.SettleDiagnostics(ctx, diagstore.SettleOptions{URI: d.URI, Version: &one, Quiet: quiet})
	if ns, ok := errors.AsType[*diagstore.NotSettledError](err); ok {
		return e, errclass.Incomplete{Err: fmt.Errorf("%s: %w; if the server only answers pulls, use --pull", d.Path, ns)}
	}
	return e, err
}

// HumanDiagnostics writes one line per diagnostic, as compilers do.
func HumanDiagnostics(w io.Writer, files []FileDiagnostics, enc document.Encoding) error {
	var b strings.Builder
	for _, f := range files {
		if len(f.Diagnostics) == 0 {
			fmt.Fprintf(&b, "%s: no diagnostics\n", f.Path)
			continue
		}
		for _, d := range f.Diagnostics {
			p := f.doc.Point(d.Range.Start, enc)
			fmt.Fprintf(&b, "%s:%d:%d: %s: %s%s\n", f.Path, p.Line, p.Col, severity(d.Severity), message(d.Message), tag(d))
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func severity(s *lsp318.DiagnosticSeverity) string {
	if s == nil {
		return "diagnostic"
	}
	switch *s {
	case lsp318.DiagnosticSeverityError:
		return "error"
	case lsp318.DiagnosticSeverityWarning:
		return "warning"
	case lsp318.DiagnosticSeverityInformation:
		return "info"
	case lsp318.DiagnosticSeverityHint:
		return "hint"
	}
	return fmt.Sprintf("severity %d", *s)
}

func message(m lsp318.DiagnosticMessage) string {
	switch v := m.Value.(type) {
	case string:
		return v
	case lsp318.MarkupContent:
		return v.Value
	}
	return fmt.Sprint(m.Value)
}

// tag renders "[source code]" when either is present.
func tag(d lsp318.Diagnostic) string {
	var parts []string
	if d.Source != nil {
		parts = append(parts, *d.Source)
	}
	if d.Code.Value != nil {
		parts = append(parts, fmt.Sprint(d.Code.Value))
	}
	if len(parts) == 0 {
		return ""
	}
	return " [" + strings.Join(parts, " ") + "]"
}
