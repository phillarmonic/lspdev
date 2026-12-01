package schema

import (
	json "encoding/json/v2"
	"errors"
	"strconv"
	"unicode/utf8"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/fixture"
)

// PositionRef points at a position in a document, in one of three forms:
//
//   - a marker name, written as a bare string ("cursor") or {marker: cursor},
//     for a {|cursor} marker in the document;
//   - an explicit {line, character}, zero-based, counted in Encoding
//     (UTF-16 when empty);
//   - a text anchor {find, occurrence, offset}: the occurrence-th match of
//     find (the first by default), moved offset code points from its start.
type PositionRef struct {
	Line       *uint32           `json:"line,omitzero"`
	Character  *uint32           `json:"character,omitzero"`
	Marker     string            `json:"marker,omitzero"`
	Encoding   document.Encoding `json:"encoding,omitzero"`
	Find       string            `json:"find,omitzero"`
	Occurrence int               `json:"occurrence,omitzero"`
	Offset     int               `json:"offset,omitzero"`
}

// UnmarshalJSON accepts a bare marker name as well as the object form.
func (p *PositionRef) UnmarshalJSON(b []byte) error {
	var name string
	if json.Unmarshal(b, &name) == nil {
		*p = PositionRef{Marker: name}
		return nil
	}
	type plain PositionRef
	return json.Unmarshal(b, (*plain)(p))
}

// IsZero reports a reference that names nothing, so omitzero drops it.
func (p PositionRef) IsZero() bool { return p == PositionRef{} }

// form names which of the three forms p uses, or "" when it mixes or
// lacks them.
func (p PositionRef) form() string {
	n, form := 0, ""
	if p.Marker != "" {
		n, form = n+1, "marker"
	}
	if p.Line != nil || p.Character != nil || p.Encoding != "" {
		n, form = n+1, "explicit"
	}
	if p.Find != "" || p.Occurrence != 0 || p.Offset != 0 {
		n, form = n+1, "anchor"
	}
	if n != 1 {
		return ""
	}
	return form
}

// RangeRef points at a range, in one of three forms:
//
//   - a range marker name, as a bare string or {marker: name}, for a
//     {[name} ... {name]} pair in the document;
//   - {start, end}, two PositionRefs;
//   - {find, occurrence}: the span of the occurrence-th match of find.
type RangeRef struct {
	Start      *PositionRef `json:"start,omitzero"`
	End        *PositionRef `json:"end,omitzero"`
	Marker     string       `json:"marker,omitzero"`
	Find       string       `json:"find,omitzero"`
	Occurrence int          `json:"occurrence,omitzero"`
}

// UnmarshalJSON accepts a bare marker name as well as the object form.
func (r *RangeRef) UnmarshalJSON(b []byte) error {
	var name string
	if json.Unmarshal(b, &name) == nil {
		*r = RangeRef{Marker: name}
		return nil
	}
	type plain RangeRef
	return json.Unmarshal(b, (*plain)(r))
}

// IsZero reports a reference that names nothing.
func (r RangeRef) IsZero() bool {
	return r.Start == nil && r.End == nil && r.Marker == "" && r.Find == "" && r.Occurrence == 0
}

func (r RangeRef) form() string {
	n, form := 0, ""
	if r.Marker != "" {
		n, form = n+1, "marker"
	}
	if r.Start != nil || r.End != nil {
		n, form = n+1, "bounds"
	}
	if r.Find != "" || r.Occurrence != 0 {
		n, form = n+1, "anchor"
	}
	if n != 1 {
		return ""
	}
	return form
}

// Versions is the LSP versions a suite runs against: one version, a list,
// or "all". YAML reads an unquoted 3.17 as a number, so numbers are
// accepted too.
type Versions []string

// UnmarshalJSON accepts a string, a number, or a list of them.
func (v *Versions) UnmarshalJSON(b []byte) error {
	var list []any
	if json.Unmarshal(b, &list) != nil {
		var one any
		if err := json.Unmarshal(b, &one); err != nil {
			return err
		}
		list = []any{one}
	}
	out := make(Versions, 0, len(list))
	for _, x := range list {
		out = append(out, versionString(x))
	}
	*v = out
	return nil
}

func versionString(x any) string {
	switch t := x.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

// Resolve returns the position p names in the fixture's text, in enc.
func (p PositionRef) Resolve(f *fixture.Fixture, enc document.Encoding) (document.Position, error) {
	switch p.form() {
	case "marker":
		return f.Position(p.Marker, enc)
	case "explicit":
		if p.Line == nil || p.Character == nil {
			return document.Position{}, errors.New("line and character are both required")
		}
		return f.ResolveExplicit(fixture.Explicit{Encoding: p.Encoding, Line: *p.Line, Character: *p.Character}, enc)
	case "anchor":
		return f.ResolveAnchor(fixture.Anchor{Find: p.Find, Occurrence: p.Occurrence, Offset: p.Offset}, enc)
	}
	return document.Position{}, errors.New("use exactly one of a marker name, {line, character}, or {find}")
}

// Resolve returns the range r names in the fixture's text, in enc. A
// {find} range spans the match.
func (r RangeRef) Resolve(f *fixture.Fixture, enc document.Encoding) (document.Range, error) {
	switch r.form() {
	case "marker":
		return f.Range(r.Marker, enc)
	case "bounds":
		if r.Start == nil || r.End == nil {
			return document.Range{}, errors.New("start and end are both required")
		}
		s, err := r.Start.Resolve(f, enc)
		if err != nil {
			return document.Range{}, err
		}
		e, err := r.End.Resolve(f, enc)
		if err != nil {
			return document.Range{}, err
		}
		return document.Range{Start: s, End: e}, nil
	case "anchor":
		a := fixture.Anchor{Find: r.Find, Occurrence: r.Occurrence}
		s, err := f.ResolveAnchor(a, enc)
		if err != nil {
			return document.Range{}, err
		}
		a.Offset = utf8.RuneCountInString(r.Find)
		e, err := f.ResolveAnchor(a, enc)
		if err != nil {
			return document.Range{}, err
		}
		return document.Range{Start: s, End: e}, nil
	}
	return document.Range{}, errors.New("use exactly one of a range marker name, {start, end}, or {find}")
}
