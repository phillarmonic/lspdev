package document

import "fmt"

// Position is a zero-based line and character, counted in some Encoding.
type Position struct {
	Line      uint32 `json:"line"`
	Character uint32 `json:"character"`
}

func (p Position) String() string { return fmt.Sprintf("%d:%d", p.Line, p.Character) }

// Less orders positions.
func (p Position) Less(q Position) bool {
	return p.Line < q.Line || p.Line == q.Line && p.Character < q.Character
}

// Range is a half-open span between two positions.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

func (r Range) String() string { return r.Start.String() + "-" + r.End.String() }

// PositionErrorKind says why a position does not address the text.
type PositionErrorKind string

// Position error kinds.
const (
	// LineOutOfRange: the line is past the last line.
	LineOutOfRange PositionErrorKind = "line-out-of-range"
	// CharacterOutOfRange: the character is past the end of its line. The
	// specification clamps it to the line end; strict conversion reports
	// it instead.
	CharacterOutOfRange PositionErrorKind = "character-out-of-range"
	// InsideCodePoint: the character splits a code point, such as the
	// middle of a UTF-16 surrogate pair or a UTF-8 sequence.
	InsideCodePoint PositionErrorKind = "inside-code-point"
	// InsideLineBreak: a byte offset between the CR and LF of a CRLF.
	InsideLineBreak PositionErrorKind = "inside-line-break"
	// OffsetOutOfRange: a byte offset outside the text.
	OffsetOutOfRange PositionErrorKind = "offset-out-of-range"
	// InvertedRange: a range whose end is before its start.
	InvertedRange PositionErrorKind = "inverted-range"
)

// PositionError reports a position or offset the text cannot resolve.
type PositionError struct {
	Kind     PositionErrorKind
	Encoding Encoding
	Position Position
	Offset   int
}

func (e *PositionError) Error() string {
	switch e.Kind {
	case OffsetOutOfRange, InsideLineBreak:
		return fmt.Sprintf("byte offset %d: %s", e.Offset, e.Kind)
	}
	return fmt.Sprintf("position %s (%s): %s", e.Position, e.Encoding, e.Kind)
}
