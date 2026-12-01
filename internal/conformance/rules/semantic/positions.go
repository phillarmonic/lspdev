package semantic

import (
	"errors"
	"slices"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/document"
)

// rangesInDocument: every range the server sends about an open document
// addresses that document's text in the negotiated encoding, or one of
// its recent texts, since the server may have answered before it read
// the client's latest change. A character
// past the end of its line is allowed, because the specification clamps
// it to the line end; a line past the end, a character inside a code
// point such as the middle of a surrogate pair, and an inverted range are
// not.
type rangesInDocument struct{}

func (rangesInDocument) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SEM-001", Title: "Ranges address the document they name",
		Severity: engine.SeverityError, Versions: both, Section: "position",
	}
}

func (rangesInDocument) Check(o *engine.Observation) {
	v, path, uri, ok := fromServer(o)
	if !ok {
		return
	}
	walk(v, path, uri, func(v any, path, uri string) {
		r, ok := asRange(v)
		if !ok || uri == "" {
			return
		}
		d, open := o.Session.Document(uri)
		if !open {
			return
		}
		problem := rangeProblem(d.Text(), r, o.Session.Encoding)
		if problem == "" || slices.ContainsFunc(o.Session.Earlier(uri), func(e engine.Snapshot) bool {
			return rangeProblem(e.Text, r, o.Session.Encoding) == ""
		}) {
			return
		}
		o.ReportURI(uri, path, "range %s does not address %s at version %d or any recent version: %s", r, uri, d.Version, problem)
	})
}

// rangeProblem says what is wrong with r in t, or "" when nothing is.
func rangeProblem(t *document.Text, r document.Range, enc document.Encoding) string {
	for _, p := range []struct {
		name string
		pos  document.Position
	}{{"start", r.Start}, {"end", r.End}} {
		_, err := t.OffsetStrict(p.pos, enc)
		pe, isPos := errors.AsType[*document.PositionError](err)
		switch {
		case err == nil, isPos && pe.Kind == document.CharacterOutOfRange:
		case isPos:
			return p.name + " " + string(pe.Kind)
		default:
			return p.name + ": " + err.Error()
		}
	}
	if r.End.Less(r.Start) {
		return string(document.InvertedRange)
	}
	return ""
}
