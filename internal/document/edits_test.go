package document

import (
	"errors"
	"math/rand/v2"
	"strings"
	"testing"
)

func pos(line, char uint32) Position { return Position{Line: line, Character: char} }

func rng(l1, c1, l2, c2 uint32) Range { return Range{Start: pos(l1, c1), End: pos(l2, c2)} }

func TestApplyEditsSpecRules(t *testing.T) {
	text := NewText("hello world\nsecond line\n")
	cases := []struct {
		name  string
		want  string
		edits []TextEdit
	}{
		{name: "replace", want: "hello there\nsecond line\n", edits: []TextEdit{
			{Range: rng(0, 6, 0, 11), NewText: "there"},
		}},
		{name: "order independent", want: "hi world\n2nd line\n", edits: []TextEdit{
			{Range: rng(1, 0, 1, 6), NewText: "2nd"},
			{Range: rng(0, 0, 0, 5), NewText: "hi"},
		}},
		{name: "inserts at one position keep array order", want: "helloABC world\nsecond line\n", edits: []TextEdit{
			{Range: rng(0, 5, 0, 5), NewText: "A"},
			{Range: rng(0, 5, 0, 5), NewText: "B"},
			{Range: rng(0, 5, 0, 5), NewText: "C"},
		}},
		{name: "insert before a replace that starts at the same position", want: "hello >there\nsecond line\n", edits: []TextEdit{
			{Range: rng(0, 6, 0, 11), NewText: "there"},
			{Range: rng(0, 6, 0, 6), NewText: ">"},
		}},
		{name: "touching ranges", want: "HELLO_world\nsecond line\n", edits: []TextEdit{
			{Range: rng(0, 0, 0, 5), NewText: "HELLO"},
			{Range: rng(0, 5, 0, 6), NewText: "_"},
		}},
		{name: "join lines", want: "hello world second line\n", edits: []TextEdit{
			{Range: rng(0, 11, 1, 0), NewText: " "},
		}},
	}
	for _, c := range cases {
		got, err := ApplyEdits(text, c.edits, UTF16)
		if err != nil || got != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

func TestOverlappingEditsAreRejected(t *testing.T) {
	text := NewText("0123456789")
	cases := [][]TextEdit{
		{{Range: rng(0, 2, 0, 6)}, {Range: rng(0, 4, 0, 8)}},
		{{Range: rng(0, 2, 0, 6)}, {Range: rng(0, 3, 0, 3), NewText: "x"}},
		{{Range: rng(0, 2, 0, 6)}, {Range: rng(0, 2, 0, 6)}},
		{{Range: rng(0, 2, 0, 6), NewText: "a"}, {Range: rng(0, 2, 0, 4), NewText: "b"}},
	}
	for i, edits := range cases {
		_, err := ApplyEdits(text, edits, UTF16)
		var oe *OverlapError
		if !errors.As(err, &oe) || oe.IndexA != 0 || oe.IndexB != 1 {
			t.Errorf("case %d: got %v", i, err)
		}
	}
	// A bad range anywhere means nothing is applied.
	_, err := ApplyEdits(text, []TextEdit{{Range: rng(0, 0, 0, 1), NewText: "x"}, {Range: rng(5, 0, 5, 0)}}, UTF16)
	var ee *EditError
	if !errors.As(err, &ee) || ee.Index != 1 {
		t.Errorf("bad range: %v", err)
	}
}

func TestContentChanges(t *testing.T) {
	d := New("file:///a", "go", 1, "a\U0001F600b\r\nline two", UTF16)
	r := rng(0, 1, 0, 3)
	if err := d.ApplyChanges(2, []Change{{Range: &r, Text: "X"}}); err != nil {
		t.Fatal(err)
	}
	if d.Content() != "aXb\r\nline two" || d.Version != 2 {
		t.Fatalf("got %q v%d", d.Content(), d.Version)
	}
	r2 := rng(1, 0, 1, 4)
	if err := d.ApplyChanges(3, []Change{{Text: "fresh\ntext"}, {Range: &r2, Text: "TEXT"}}); err != nil {
		t.Fatal(err)
	}
	if d.Content() != "fresh\nTEXT" {
		t.Fatalf("got %q", d.Content())
	}
	var ve *VersionError
	if err := d.ApplyChanges(3, nil); !errors.As(err, &ve) {
		t.Errorf("same version: %v", err)
	}
	bad := rng(9, 0, 9, 0)
	var ce *ChangeError
	if err := d.ApplyChanges(4, []Change{{Text: "gone"}, {Range: &bad, Text: "x"}}); !errors.As(err, &ce) || ce.Index != 1 {
		t.Errorf("bad change: %v", err)
	}
	if d.Content() != "fresh\nTEXT" || d.Version != 3 {
		t.Errorf("failed change was partly applied: %q v%d", d.Content(), d.Version)
	}
}

// alphabet mixes single-unit, multi-byte, astral, and combining runes plus
// both line break styles. A bare CR is left out because an insert can merge
// it with a following LF into one break, which no inverse can split.
var alphabet = []string{"a", "b", " ", "\n", "\r\n", "\u00e9", "e\u0301", "\u65e5", "\U0001F600", "\U0001F9D1\u200d\U0001F4BB", "\t"}

func randomString(r *rand.Rand, n int) string {
	var b strings.Builder
	for range n {
		b.WriteString(alphabet[r.IntN(len(alphabet))])
	}
	return b.String()
}

// randomEdits picks sorted, non-overlapping spans of valid boundaries.
func randomEdits(r *rand.Rand, t *Text, enc Encoding) []TextEdit {
	s := t.String()
	var cuts []int
	for off := 0; off <= len(s); off++ {
		if _, err := t.Position(off, enc); err == nil {
			cuts = append(cuts, off)
		}
	}
	var edits []TextEdit
	for i := 0; i < len(cuts); {
		if r.IntN(4) != 0 {
			i++
			continue
		}
		j := i + r.IntN(3)
		if j >= len(cuts) {
			j = len(cuts) - 1
		}
		start, _ := t.Position(cuts[i], enc)
		end, _ := t.Position(cuts[j], enc)
		edits = append(edits, TextEdit{Range: Range{Start: start, End: end}, NewText: randomString(r, r.IntN(3))})
		i = j + 1
	}
	r.Shuffle(len(edits), func(a, b int) { edits[a], edits[b] = edits[b], edits[a] })
	return edits
}

// TestRandomEditsInvert applies random edit lists in every encoding, then
// their inverse, and requires the original text back.
func TestRandomEditsInvert(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for iter := range 500 {
		original := randomString(r, 1+r.IntN(30))
		text := NewText(original)
		for _, enc := range Encodings {
			edits := randomEdits(r, text, enc)
			after, err := ApplyEdits(text, edits, enc)
			if err != nil {
				t.Fatalf("iter %d %s: apply %v: %v", iter, enc, edits, err)
			}
			inverse, err := InvertEdits(text, edits, enc)
			if err != nil {
				t.Fatalf("iter %d %s: invert: %v", iter, enc, err)
			}
			back, err := ApplyEdits(NewText(after), inverse, enc)
			if err != nil {
				t.Fatalf("iter %d %s: apply inverse: %v", iter, enc, err)
			}
			if back != original {
				t.Fatalf("iter %d %s: %q -> %q -> %q", iter, enc, original, after, back)
			}
		}
	}
}
