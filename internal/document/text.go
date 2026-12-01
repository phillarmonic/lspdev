package document

import (
	"errors"
	"math"
	"sort"
	"unicode/utf8"
)

// Text is immutable document content with a line index. Lines end at
// "\n", "\r\n", or "\r", as the specification defines.
type Text struct {
	s string
	// starts holds the byte offset of each line's first byte.
	starts []int
}

// NewText indexes s.
func NewText(s string) *Text {
	t := &Text{s: s, starts: []int{0}}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\n':
			t.starts = append(t.starts, i+1)
		case '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			t.starts = append(t.starts, i+1)
		}
	}
	return t
}

// String returns the content.
func (t *Text) String() string { return t.s }

// LineCount is the number of lines, counting the empty line after a final
// line break.
func (t *Text) LineCount() int { return len(t.starts) }

// lineBounds returns where line n's content starts and ends, excluding its
// line break, and where the next line starts.
func (t *Text) lineBounds(n int) (start, end, next int) {
	start = t.starts[n]
	next = len(t.s)
	if n+1 < len(t.starts) {
		next = t.starts[n+1]
	}
	end = next
	if end > start && t.s[end-1] == '\n' {
		end--
	}
	if end > start && t.s[end-1] == '\r' {
		end--
	}
	return start, end, next
}

// Line returns line n's content without its line break.
func (t *Text) Line(n int) string {
	start, end, _ := t.lineBounds(n)
	return t.s[start:end]
}

// Offset converts p to a byte offset. A character past the end of its line
// is clamped to the line end, as the specification requires.
func (t *Text) Offset(p Position, enc Encoding) (int, error) {
	off, err := t.offset(p, enc)
	if pe, ok := errors.AsType[*PositionError](err); ok && pe.Kind == CharacterOutOfRange {
		return pe.Offset, nil
	}
	return off, err
}

// OffsetStrict converts p to a byte offset and reports a character past the
// end of its line as CharacterOutOfRange.
func (t *Text) OffsetStrict(p Position, enc Encoding) (int, error) {
	return t.offset(p, enc)
}

func (t *Text) offset(p Position, enc Encoding) (int, error) {
	if int(p.Line) >= len(t.starts) {
		return 0, &PositionError{Kind: LineOutOfRange, Encoding: enc, Position: p}
	}
	start, end, _ := t.lineBounds(int(p.Line))
	want := int(p.Character)
	units := 0
	for i := start; i < end; {
		if units == want {
			return i, nil
		}
		r, size := utf8.DecodeRuneInString(t.s[i:end])
		units += enc.units(r, size)
		if units > want {
			return 0, &PositionError{Kind: InsideCodePoint, Encoding: enc, Position: p}
		}
		i += size
	}
	if units == want {
		return end, nil
	}
	return end, &PositionError{Kind: CharacterOutOfRange, Encoding: enc, Position: p, Offset: end}
}

// Position converts a byte offset to a position in enc.
func (t *Text) Position(offset int, enc Encoding) (Position, error) {
	if offset < 0 || offset > len(t.s) {
		return Position{}, &PositionError{Kind: OffsetOutOfRange, Encoding: enc, Offset: offset}
	}
	line := sort.Search(len(t.starts), func(i int) bool { return t.starts[i] > offset }) - 1
	start, end, _ := t.lineBounds(line)
	if offset > end {
		return Position{}, &PositionError{Kind: InsideLineBreak, Encoding: enc, Offset: offset}
	}
	units := 0
	for i := start; i < offset; {
		r, size := utf8.DecodeRuneInString(t.s[i:end])
		if i+size > offset {
			return Position{}, &PositionError{Kind: InsideCodePoint, Encoding: enc, Offset: offset}
		}
		units += enc.units(r, size)
		i += size
	}
	return Position{Line: u32(line), Character: u32(units)}, nil
}

// Span converts a range to byte offsets, clamping characters per the
// specification.
func (t *Text) Span(r Range, enc Encoding) (start, end int, err error) {
	if start, err = t.Offset(r.Start, enc); err != nil {
		return 0, 0, err
	}
	if end, err = t.Offset(r.End, enc); err != nil {
		return 0, 0, err
	}
	if end < start {
		return 0, 0, &PositionError{Kind: InvertedRange, Encoding: enc, Position: r.End}
	}
	return start, end, nil
}

// Convert re-expresses p from one encoding in another.
func (t *Text) Convert(p Position, from, to Encoding) (Position, error) {
	off, err := t.OffsetStrict(p, from)
	if err != nil {
		return Position{}, err
	}
	return t.Position(off, to)
}

// u32 narrows a count bounded by the text length, saturating rather than
// wrapping for texts past 4 GiB.
func u32(n int) uint32 {
	if n < 0 {
		return 0
	}
	if n > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(n)
}
