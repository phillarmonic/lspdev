package document

import (
	"fmt"
	"slices"
	"strings"
)

// TextEdit replaces Range with NewText.
type TextEdit struct {
	NewText string
	Range   Range
}

// OverlapError reports two edits of one list whose ranges overlap, which
// the specification forbids.
type OverlapError struct {
	First, Second  Range
	IndexA, IndexB int
}

func (e *OverlapError) Error() string {
	return fmt.Sprintf("edits %d (%s) and %d (%s) overlap", e.IndexA, e.First, e.IndexB, e.Second)
}

// EditError locates an edit whose range does not address the text.
type EditError struct {
	Err   error
	Index int
}

func (e *EditError) Error() string { return fmt.Sprintf("edit %d: %v", e.Index, e.Err) }
func (e *EditError) Unwrap() error { return e.Err }

type span struct {
	text       string
	start, end int
	index      int
}

// resolve converts edits to byte spans sorted by start. Inserts at the same
// position keep their array order. It rejects overlapping ranges.
func resolve(t *Text, edits []TextEdit, enc Encoding) ([]span, error) {
	spans := make([]span, len(edits))
	for i, e := range edits {
		start, end, err := t.Span(e.Range, enc)
		if err != nil {
			return nil, &EditError{Index: i, Err: err}
		}
		spans[i] = span{start: start, end: end, text: e.NewText, index: i}
	}
	// Sort by start; at one offset, inserts go before the edit that
	// replaces text from there. The stable sort keeps array order among
	// inserts at the same position.
	slices.SortStableFunc(spans, func(a, b span) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return (a.end - a.start) - (b.end - b.start)
	})
	for i := 1; i < len(spans); i++ {
		prev, cur := spans[i-1], spans[i]
		// Touching ranges are fine; a range that ends past the next one's
		// start overlaps it.
		if prev.end > cur.start {
			a, b := min(prev.index, cur.index), max(prev.index, cur.index)
			return nil, &OverlapError{IndexA: a, IndexB: b, First: edits[a].Range, Second: edits[b].Range}
		}
	}
	return spans, nil
}

// ApplyEdits applies a TextEdit list to t and returns the new content. All
// ranges refer to t, so the result does not depend on the array order,
// except that inserts at the same position appear in array order. Nothing
// is applied when any edit is invalid.
func ApplyEdits(t *Text, edits []TextEdit, enc Encoding) (string, error) {
	spans, err := resolve(t, edits, enc)
	if err != nil {
		return "", err
	}
	s := t.String()
	var b strings.Builder
	last := 0
	for _, sp := range spans {
		b.WriteString(s[last:sp.start])
		b.WriteString(sp.text)
		last = sp.end
	}
	b.WriteString(s[last:])
	return b.String(), nil
}

// InvertEdits returns edits that, applied to the result of
// ApplyEdits(t, edits, enc), restore t.
func InvertEdits(t *Text, edits []TextEdit, enc Encoding) ([]TextEdit, error) {
	spans, err := resolve(t, edits, enc)
	if err != nil {
		return nil, err
	}
	result, err := ApplyEdits(t, edits, enc)
	if err != nil {
		return nil, err
	}
	after := NewText(result)
	s := t.String()
	inverse := make([]TextEdit, 0, len(spans))
	shift := 0
	for _, sp := range spans {
		newStart := sp.start + shift
		newEnd := newStart + len(sp.text)
		start, err := after.Position(newStart, enc)
		if err != nil {
			return nil, err
		}
		end, err := after.Position(newEnd, enc)
		if err != nil {
			return nil, err
		}
		inverse = append(inverse, TextEdit{Range: Range{Start: start, End: end}, NewText: s[sp.start:sp.end]})
		shift += len(sp.text) - (sp.end - sp.start)
	}
	return inverse, nil
}
