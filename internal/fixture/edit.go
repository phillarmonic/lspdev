package fixture

import (
	"github.com/phillarmonic/lspdev/internal/document"
)

// Replace returns a copy of the fixture with the range r, counted in enc,
// replaced by text, which is taken literally. Markers before the range
// stay put, markers after it move with the text that follows them, and
// markers strictly inside it are dropped, because the text they named is
// gone. A range end that sits exactly at the replaced span's edge keeps
// its side: a marker at the start stays before the new text, and one at
// the end follows it.
func (f *Fixture) Replace(r document.Range, enc document.Encoding, text string) (*Fixture, error) {
	start, end, err := f.text.Span(r, enc)
	if err != nil {
		return nil, err
	}
	src := f.text.String()
	delta := len(text) - (end - start)
	move := func(off int) (int, bool) {
		switch {
		case off <= start:
			return off, true
		case off >= end:
			return off + delta, true
		}
		return 0, false
	}
	out := &Fixture{
		text:      document.NewText(src[:start] + text + src[end:]),
		positions: map[string]int{},
		ranges:    map[string][2]int{},
	}
	for name, off := range f.positions {
		if n, ok := move(off); ok {
			out.positions[name] = n
		}
	}
	for name, span := range f.ranges {
		s, ok1 := move(span[0])
		e, ok2 := move(span[1])
		if ok1 && ok2 {
			out.ranges[name] = [2]int{s, e}
		}
	}
	return out, nil
}

// Plain wraps text that has no markers, so anchors and explicit positions
// resolve against it. Unlike Parse, it never reads marker syntax.
func Plain(text string) *Fixture {
	return &Fixture{text: document.NewText(text), positions: map[string]int{}, ranges: map[string][2]int{}}
}
