package fixture

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/phillarmonic/lspdev/internal/document"
)

// Anchor finds a position by text: the Occurrence-th match of Find (1 by
// default), moved Offset code points from the start of the match. A
// negative Offset moves left; Offset may equal the length of Find to point
// just past the match.
type Anchor struct {
	Find       string `json:"find"`
	Occurrence int    `json:"occurrence,omitzero"`
	Offset     int    `json:"offset,omitzero"`
}

// Explicit is a line and character counted in Encoding (UTF-16 when
// empty), the encoding the scenario author wrote it in.
type Explicit struct {
	Encoding  document.Encoding `json:"encoding,omitzero"`
	Line      uint32            `json:"line"`
	Character uint32            `json:"character"`
}

// ResolveAnchor returns the position of a in enc.
func (f *Fixture) ResolveAnchor(a Anchor, enc document.Encoding) (document.Position, error) {
	off, err := anchorOffset(f.text.String(), a)
	if err != nil {
		return document.Position{}, err
	}
	p, err := f.text.Position(off, enc)
	if err != nil {
		return document.Position{}, &ResolveError{Detail: fmt.Sprintf("anchor %q", a.Find), Err: err}
	}
	return p, nil
}

func anchorOffset(text string, a Anchor) (int, error) {
	if a.Find == "" {
		return 0, &ResolveError{Detail: "anchor has an empty find"}
	}
	n := a.Occurrence
	if n == 0 {
		n = 1
	}
	if n < 0 {
		return 0, &ResolveError{Detail: fmt.Sprintf("anchor %q: occurrence %d is negative", a.Find, n)}
	}
	at, from := -1, 0
	for range n {
		i := strings.Index(text[from:], a.Find)
		if i < 0 {
			return 0, &ResolveError{Detail: fmt.Sprintf("anchor %q: occurrence %d not found (%d in the text)", a.Find, n, strings.Count(text, a.Find))}
		}
		at = from + i
		from = at + len(a.Find)
	}
	off := at
	for step := a.Offset; step > 0; step-- {
		if off >= len(text) {
			return 0, &ResolveError{Detail: fmt.Sprintf("anchor %q: offset %d runs past the end", a.Find, a.Offset)}
		}
		_, size := utf8.DecodeRuneInString(text[off:])
		off += size
	}
	for step := a.Offset; step < 0; step++ {
		if off == 0 {
			return 0, &ResolveError{Detail: fmt.Sprintf("anchor %q: offset %d runs past the start", a.Find, a.Offset)}
		}
		_, size := utf8.DecodeLastRuneInString(text[:off])
		off -= size
	}
	return off, nil
}

// ResolveExplicit checks e against the text strictly, in the encoding it
// was written in, and converts it to enc.
func (f *Fixture) ResolveExplicit(e Explicit, enc document.Encoding) (document.Position, error) {
	from := e.Encoding
	if from == "" {
		from = document.UTF16
	}
	p := document.Position{Line: e.Line, Character: e.Character}
	off, err := f.text.OffsetStrict(p, from)
	if err != nil {
		// The document's error already names the position and encoding.
		return document.Position{}, &ResolveError{Err: err}
	}
	out, err := f.text.Position(off, enc)
	if err != nil {
		return document.Position{}, &ResolveError{Detail: fmt.Sprintf("position %s (%s)", p, from), Err: err}
	}
	return out, nil
}
