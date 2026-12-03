package fixture

import (
	"errors"
	"fmt"
	"slices"

	"github.com/phillarmonic/lspdev/internal/document"
)

// Options configure Parse.
type Options struct {
	// File names the fixture in error messages.
	File string
	// Delimiters default to DefaultDelimiters.
	Delimiters Delimiters
}

// Fixture is a document with its markers stripped. Named positions and
// ranges are kept as byte offsets into the clean text and converted on
// request, so one fixture serves every position encoding.
type Fixture struct {
	text      *document.Text
	positions map[string]int
	ranges    map[string][2]int
}

// Parse strips markers from src. Positions are written {|name}; ranges
// open with {[name} and close with {name]}. Ranges may nest or overlap.
// A doubled opening delimiter before marker syntax keeps the marker text
// literally: {{|x} becomes {|x}. Malformed, duplicate, unclosed, and
// unmatched markers fail with a *MarkerError, which exits with the usage
// class.
func Parse(src string, opts Options) (*Fixture, error) {
	d := opts.Delimiters
	if d.Open == "" || d.Close == "" {
		d = DefaultDelimiters
	}
	s := &scanner{src: src, file: opts.File, d: d}
	if err := s.scan(); err != nil {
		return nil, err
	}
	clean := s.clean.String()
	f := &Fixture{text: document.NewText(clean), positions: map[string]int{}, ranges: map[string][2]int{}}
	open := map[string]marker{}
	seen := map[string]bool{}
	for _, m := range s.markers {
		if _, err := f.text.Position(m.offset, document.UTF16); err != nil {
			problem := SplitCodePoint
			if pe, ok := errors.AsType[*document.PositionError](err); ok && pe.Kind == document.InsideLineBreak {
				problem = SplitLineBreak
			}
			return nil, &MarkerError{File: opts.File, Line: m.line, Column: m.column, Marker: m.text, Problem: problem}
		}
		switch m.kind {
		case markPosition, markRangeStart:
			if seen[m.name] {
				return nil, &MarkerError{File: opts.File, Line: m.line, Column: m.column, Marker: m.text, Problem: Duplicate}
			}
			seen[m.name] = true
			if m.kind == markPosition {
				f.positions[m.name] = m.offset
			} else {
				open[m.name] = m
			}
		case markRangeEnd:
			start, ok := open[m.name]
			if !ok {
				return nil, &MarkerError{File: opts.File, Line: m.line, Column: m.column, Marker: m.text, Problem: Unknown}
			}
			delete(open, m.name)
			f.ranges[m.name] = [2]int{start.offset, m.offset}
		}
	}
	if len(open) > 0 {
		// Report the earliest unclosed range so the message is stable.
		first := slices.MinFunc(mapValues(open), func(a, b marker) int { return a.offset - b.offset })
		return nil, &MarkerError{File: opts.File, Line: first.line, Column: first.column, Marker: first.text, Problem: Unclosed}
	}
	return f, nil
}

func mapValues(m map[string]marker) []marker {
	out := make([]marker, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// Text returns the clean text, byte for byte the fixture without markers.
func (f *Fixture) Text() string { return f.text.String() }

// Document returns the clean text as a document.Text.
func (f *Fixture) Document() *document.Text { return f.text }

// Names lists the marker names, sorted.
func (f *Fixture) Names() []string {
	var out []string
	for n := range f.positions {
		out = append(out, n)
	}
	for n := range f.ranges {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// IsPosition reports a {|name} position marker. A range name returns
// false: it names a span, even when the span is empty.
func (f *Fixture) IsPosition(name string) bool {
	_, ok := f.positions[name]
	return ok
}

// Position returns a named position in enc. A range name returns its start.
func (f *Fixture) Position(name string, enc document.Encoding) (document.Position, error) {
	if off, ok := f.positions[name]; ok {
		return f.text.Position(off, enc)
	}
	if r, ok := f.ranges[name]; ok {
		return f.text.Position(r[0], enc)
	}
	return document.Position{}, &ResolveError{Detail: fmt.Sprintf("no marker named %q", name)}
}

// Range returns a named range in enc. A position name returns an empty
// range at that position.
func (f *Fixture) Range(name string, enc document.Encoding) (document.Range, error) {
	span, ok := f.ranges[name]
	if !ok {
		off, isPos := f.positions[name]
		if !isPos {
			return document.Range{}, &ResolveError{Detail: fmt.Sprintf("no marker named %q", name)}
		}
		span = [2]int{off, off}
	}
	start, err := f.text.Position(span[0], enc)
	if err != nil {
		return document.Range{}, err
	}
	end, err := f.text.Position(span[1], enc)
	if err != nil {
		return document.Range{}, err
	}
	return document.Range{Start: start, End: end}, nil
}
