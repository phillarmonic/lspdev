package fixture

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

var angle = Delimiters{Open: "<<", Close: ">>"}

func load(t *testing.T, name string, d Delimiters) (*Fixture, string) {
	t.Helper()
	marked, err := os.ReadFile("testdata/" + name + ".marked")
	if err != nil {
		t.Fatal(err)
	}
	clean, err := os.ReadFile("testdata/" + name + ".clean")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(string(marked), Options{File: name + ".marked", Delimiters: d})
	if err != nil {
		t.Fatal(err)
	}
	return f, string(clean)
}

// TestCleanTextIsByteExact compares the stripped text with a clean file
// written by hand.
func TestCleanTextIsByteExact(t *testing.T) {
	for _, c := range []struct {
		name string
		d    Delimiters
	}{{"drun_spec", angle}, {"pog_source", Delimiters{}}, {"emoji_crlf", Delimiters{}}} {
		t.Run(c.name, func(t *testing.T) {
			f, want := load(t, c.name, c.d)
			if f.Text() != want {
				t.Fatalf("clean text differs\nwant %q\ngot  %q", want, f.Text())
			}
		})
	}
}

type posCase struct {
	name string
	enc  document.Encoding
	want document.Position
}

func checkPositions(t *testing.T, f *Fixture, cases []posCase) {
	t.Helper()
	for _, c := range cases {
		got, err := f.Position(c.name, c.enc)
		if err != nil {
			t.Fatalf("%s %s: %v", c.name, c.enc, err)
		}
		if got != c.want {
			t.Errorf("%s %s = %s, want %s", c.name, c.enc, got, c.want)
		}
	}
}

func TestDrunSpecWithCustomDelimiters(t *testing.T) {
	f, _ := load(t, "drun_spec", angle)
	// {$name} is drun interpolation and stays as text under << >>.
	checkPositions(t, f, []posCase{{"cmd", document.UTF16, document.Position{Line: 4, Character: 32}}})
	r, err := f.Range("build", document.UTF16)
	if err != nil {
		t.Fatal(err)
	}
	if r != (document.Range{Start: document.Position{Line: 2, Character: 6}, End: document.Position{Line: 2, Character: 11}}) {
		t.Errorf("build = %s", r)
	}
	if got := f.Names(); strings.Join(got, ",") != "build,call,cmd" {
		t.Errorf("names = %v", got)
	}
}

func TestPogSourceWithEscapesAndEmoji(t *testing.T) {
	f, _ := load(t, "pog_source", Delimiters{})
	// "    let msg = "héllo, " + " — é is 2 bytes, 1 UTF-16 unit.
	checkPositions(t, f, []posCase{
		{"arg", document.UTF16, document.Position{Line: 1, Character: 26}},
		{"arg", document.UTF8, document.Position{Line: 1, Character: 27}},
		// 🎉 is one code point, two UTF-16 units, four UTF-8 bytes.
		{"after_emoji", document.UTF16, document.Position{Line: 7, Character: 13}},
		{"after_emoji", document.UTF32, document.Position{Line: 7, Character: 12}},
		{"after_emoji", document.UTF8, document.Position{Line: 7, Character: 15}},
	})
	sig, err := f.Range("sig", document.UTF16)
	if err != nil {
		t.Fatal(err)
	}
	if sig.Start.Character != 3 || sig.End.Character != 26 {
		t.Errorf("sig = %s", sig)
	}
}

func TestEmojiAndCRLF(t *testing.T) {
	f, _ := load(t, "emoji_crlf", Delimiters{})
	checkPositions(t, f, []posCase{
		// 👋🏽 is two code points: 4 UTF-16 units, 8 UTF-8 bytes.
		{"wave", document.UTF16, document.Position{Line: 0, Character: 13}},
		{"wave", document.UTF32, document.Position{Line: 0, Character: 11}},
		{"wave", document.UTF8, document.Position{Line: 0, Character: 17}},
		{"clef", document.UTF16, document.Position{Line: 2, Character: 13}},
	})
	r, err := f.Range("two", document.UTF16)
	if err != nil {
		t.Fatal(err)
	}
	// The range spans the CRLF: it ends on the next line, not inside the break.
	if r != (document.Range{Start: document.Position{Line: 1}, End: document.Position{Line: 2, Character: 4}}) {
		t.Errorf("two = %s", r)
	}
}

func TestNestedAndOverlappingRanges(t *testing.T) {
	f, err := Parse("{[outer}a{[inner}b{[cross}c{inner]}d{outer]}e{cross]}", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if f.Text() != "abcde" {
		t.Fatalf("text %q", f.Text())
	}
	for name, want := range map[string][2]uint32{"outer": {0, 4}, "inner": {1, 3}, "cross": {2, 5}} {
		r, err := f.Range(name, document.UTF16)
		if err != nil {
			t.Fatal(err)
		}
		if r.Start.Character != want[0] || r.End.Character != want[1] {
			t.Errorf("%s = %s, want %v", name, r, want)
		}
	}
	// A position name works as an empty range and a range name as a position.
	f, _ = Parse("ab{|p}c", Options{})
	if r, _ := f.Range("p", document.UTF16); r.Start != r.End || r.Start.Character != 2 {
		t.Errorf("empty range = %s", r)
	}
}

func TestNonMarkersStayText(t *testing.T) {
	for _, src := range []string{"if x {", "{}", "{name}", "map{k]v}", "{{a}}", "{ [x}"} {
		f, err := Parse(src, Options{})
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		if f.Text() != src {
			t.Errorf("%q became %q", src, f.Text())
		}
	}
	f, err := Parse("{{[r} and {{r]}", Options{})
	if err != nil || f.Text() != "{[r} and {r]}" {
		t.Errorf("escaped range markers: %q %v", f.Text(), err)
	}
}

// TestMalformedMarkers checks every failure names the file, line, and
// marker, and exits with the usage class.
func TestMalformedMarkers(t *testing.T) {
	cases := []struct {
		src, marker string
		problem     Problem
		line, col   int
	}{
		{"a\nb {|} c", "{|} c", Malformed, 2, 3},
		{"x {|na me}", "{|na me}", Malformed, 1, 3},
		{"{[r\n", "{[r", Malformed, 1, 1},
		{"{[r}\n", "{[r}", Unclosed, 1, 1},
		{"{|a} {|a}", "{|a}", Duplicate, 1, 6},
		{"{|a} {[a}x{a]}", "{[a}", Duplicate, 1, 6},
		{"ok\n  🎉{[open}x", "{[open}", Unclosed, 2, 4},
		{"x{gone]}", "{gone]}", Unknown, 1, 2},
		// The lone CR before the marker is a line break in the annotated source.
		{"a\r{|p}\nb", "{|p}", SplitLineBreak, 2, 1},
		{"\xea{|A}\xa9\xa9", "{|A}", SplitCodePoint, 1, 2},
	}
	for _, c := range cases {
		_, err := Parse(c.src, Options{File: "case.lsp"})
		me, ok := errors.AsType[*MarkerError](err)
		if !ok {
			t.Fatalf("%q: want *MarkerError, got %v", c.src, err)
		}
		if me.Problem != c.problem || me.Line != c.line || me.Column != c.col || !strings.HasPrefix(me.Marker, strings.TrimSuffix(c.marker, "\n")) {
			t.Errorf("%q: got %+v, want %s at %d:%d %q", c.src, *me, c.problem, c.line, c.col, c.marker)
		}
		if msg := err.Error(); !strings.HasPrefix(msg, "case.lsp:") || !strings.Contains(msg, string(c.problem)) {
			t.Errorf("%q: message %q", c.src, msg)
		}
		if errclass.ExitCode(err) != errclass.ExitUsage {
			t.Errorf("%q: exit %d", c.src, errclass.ExitCode(err))
		}
	}
}

func TestAnchors(t *testing.T) {
	f, err := Parse("let 🎉 = 1;\nlet 🎉 = 2;\n", Options{})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		enc  document.Encoding
		a    Anchor
		want document.Position
	}{
		{document.UTF16, Anchor{Find: "🎉"}, document.Position{Line: 0, Character: 4}},
		{document.UTF16, Anchor{Find: "🎉", Occurrence: 2, Offset: 1}, document.Position{Line: 1, Character: 6}},
		{document.UTF8, Anchor{Find: "🎉", Occurrence: 2, Offset: 1}, document.Position{Line: 1, Character: 8}},
		{document.UTF32, Anchor{Find: "= 2", Offset: -2}, document.Position{Line: 1, Character: 4}},
	}
	for _, c := range cases {
		got, err := f.ResolveAnchor(c.a, c.enc)
		if err != nil || got != c.want {
			t.Errorf("%+v %s = %s, %v; want %s", c.a, c.enc, got, err, c.want)
		}
	}
	for _, bad := range []Anchor{{}, {Find: "🎉", Occurrence: 3}, {Find: "let", Offset: -1}, {Find: "2;\n", Offset: 4}, {Find: "x", Occurrence: -1}} {
		if _, err := f.ResolveAnchor(bad, document.UTF16); errclass.ExitCode(err) != errclass.ExitUsage {
			t.Errorf("%+v: want usage error, got %v", bad, err)
		}
	}
}

func TestExplicitPositions(t *testing.T) {
	f, err := Parse("a🎉b\n", Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.ResolveExplicit(Explicit{Line: 0, Character: 3}, document.UTF8)
	if err != nil || got != (document.Position{Character: 5}) {
		t.Errorf("utf-16 3 → utf-8 = %s, %v", got, err)
	}
	got, err = f.ResolveExplicit(Explicit{Line: 0, Character: 2, Encoding: document.UTF32}, document.UTF16)
	if err != nil || got != (document.Position{Character: 3}) {
		t.Errorf("utf-32 2 → utf-16 = %s, %v", got, err)
	}
	// Inside the surrogate pair and past the line are rejected, not clamped.
	for _, bad := range []Explicit{{Character: 2}, {Character: 9}, {Line: 5}} {
		_, err := f.ResolveExplicit(bad, document.UTF16)
		if _, ok := errors.AsType[*document.PositionError](err); !ok || errclass.ExitCode(err) != errclass.ExitUsage {
			t.Errorf("%+v: got %v", bad, err)
		}
	}
}
