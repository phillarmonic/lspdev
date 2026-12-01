package document

import (
	"errors"
	"os"
	"testing"
	"unicode/utf8"
)

func fixture(t *testing.T) *Text {
	t.Helper()
	b, err := os.ReadFile("testdata/multilingual.txt")
	if err != nil {
		t.Fatal(err)
	}
	return NewText(string(b))
}

// TestRoundTripEveryEncoding converts every code point boundary of the
// multilingual fixture to a position and back, in every encoding, and also
// across encodings.
func TestRoundTripEveryEncoding(t *testing.T) {
	text := fixture(t)
	s := text.String()
	boundaries := 0
	for off := 0; off <= len(s); off++ {
		if off < len(s) && !utf8.RuneStart(s[off]) {
			continue
		}
		if off > 0 && off < len(s) && s[off-1] == '\r' && s[off] == '\n' {
			continue // between CR and LF is not a position
		}
		boundaries++
		for _, enc := range Encodings {
			p, err := text.Position(off, enc)
			if err != nil {
				t.Fatalf("offset %d %s: %v", off, enc, err)
			}
			back, err := text.OffsetStrict(p, enc)
			if err != nil || back != off {
				t.Fatalf("offset %d -> %s (%s) -> %d, %v", off, p, enc, back, err)
			}
			for _, to := range Encodings {
				q, err := text.Convert(p, enc, to)
				if err != nil {
					t.Fatalf("convert %s %s->%s: %v", p, enc, to, err)
				}
				if again, _ := text.OffsetStrict(q, to); again != off {
					t.Fatalf("convert %s %s->%s gave %s at offset %d, want %d", p, enc, to, q, again, off)
				}
			}
		}
	}
	if boundaries < 150 {
		t.Fatalf("fixture too small: %d boundaries", boundaries)
	}
}

func TestKnownColumns(t *testing.T) {
	text := NewText("a\U0001F600b")
	cases := []struct {
		enc  Encoding
		char uint32
	}{{UTF8, 5}, {UTF16, 3}, {UTF32, 2}}
	for _, c := range cases {
		off, err := text.OffsetStrict(Position{Character: c.char}, c.enc)
		if err != nil || off != 5 {
			t.Errorf("%s char %d -> %d, %v; want byte 5", c.enc, c.char, off, err)
		}
	}
}

func TestRejectsPositionsInsideCodePoints(t *testing.T) {
	text := NewText("a\U0001F600b")
	for _, c := range []struct {
		enc  Encoding
		char uint32
	}{{UTF16, 2}, {UTF8, 2}, {UTF8, 4}} {
		_, err := text.Offset(Position{Character: c.char}, c.enc)
		var pe *PositionError
		if !errors.As(err, &pe) || pe.Kind != InsideCodePoint {
			t.Errorf("%s char %d: got %v, want inside-code-point", c.enc, c.char, err)
		}
	}
	if _, err := text.Position(2, UTF16); err == nil {
		t.Error("byte offset inside a UTF-8 sequence accepted")
	}
}

func TestLineBreaksAndClamping(t *testing.T) {
	text := NewText("ab\r\ncd\ref\n")
	if text.LineCount() != 4 {
		t.Fatalf("lines %d", text.LineCount())
	}
	for i, want := range []string{"ab", "cd", "ef", ""} {
		if got := text.Line(i); got != want {
			t.Errorf("line %d = %q, want %q", i, got, want)
		}
	}
	// Past the line end: clamp to the end of "ab", before the CRLF.
	if off, err := text.Offset(Position{Line: 0, Character: 99}, UTF16); err != nil || off != 2 {
		t.Errorf("clamped offset %d, %v", off, err)
	}
	var pe *PositionError
	if _, err := text.OffsetStrict(Position{Line: 0, Character: 99}, UTF16); !errors.As(err, &pe) || pe.Kind != CharacterOutOfRange {
		t.Errorf("strict: %v", err)
	}
	if _, err := text.Offset(Position{Line: 4}, UTF16); !errors.As(err, &pe) || pe.Kind != LineOutOfRange {
		t.Errorf("line 4: %v", err)
	}
	if _, err := text.Position(3, UTF16); !errors.As(err, &pe) || pe.Kind != InsideLineBreak {
		t.Errorf("between CR and LF: %v", err)
	}
	if _, _, err := text.Span(Range{Start: Position{Line: 1}, End: Position{Line: 0}}, UTF16); !errors.As(err, &pe) || pe.Kind != InvertedRange {
		t.Errorf("inverted: %v", err)
	}
}

func TestParseEncoding(t *testing.T) {
	if e, _ := ParseEncoding(""); e != UTF16 {
		t.Errorf("default %s", e)
	}
	if _, err := ParseEncoding("utf-7"); err == nil {
		t.Error("utf-7 accepted")
	}
}
