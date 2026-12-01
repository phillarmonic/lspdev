package fixture_test

import (
	"testing"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/fixture"
)

func TestReplaceMovesMarkers(t *testing.T) {
	f, err := fixture.Parse("let {|a}a = {[val}1{val]} # é{|end}\n", fixture.Options{})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := f.Range("val", document.UTF16)
	g, err := f.Replace(r, document.UTF16, "42 + x")
	if err != nil {
		t.Fatal(err)
	}
	if g.Text() != "let a = 42 + x # é\n" {
		t.Fatalf("text %q", g.Text())
	}
	for name, want := range map[string]document.Position{"a": {Line: 0, Character: 4}, "end": {Line: 0, Character: 18}} {
		if p, perr := g.Position(name, document.UTF16); perr != nil || p != want {
			t.Errorf("%s: %v, %v; want %v", name, p, perr, want)
		}
	}
	if rr, rerr := g.Range("val", document.UTF16); rerr != nil || rr.Start.Character != 8 || rr.End.Character != 14 {
		t.Errorf("val: %v, %v", rr, rerr)
	}
	// The original is untouched.
	if f.Text() != "let a = 1 # é\n" {
		t.Errorf("original changed: %q", f.Text())
	}
	// A marker inside the replaced text is gone.
	whole := document.Range{Start: document.Position{}, End: document.Position{Line: 0, Character: 9}}
	h, err := f.Replace(whole, document.UTF16, "x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Position("a", document.UTF16); err == nil {
		t.Error("a marker inside a replaced range survives")
	}
	if _, err := f.Replace(document.Range{End: document.Position{Line: 5}}, document.UTF16, ""); err == nil {
		t.Error("a range past the end is refused")
	}
}
