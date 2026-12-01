package lab

import (
	"bytes"
	"strings"
	"testing"
)

func TestAnalyzeDefinitionsAndReferences(t *testing.T) {
	src := "let x = 1\r\nlet y = x + z # x in a comment\ny\nlet x = 2\n"
	a := analyze(src)
	if strings.Join(a.order, ",") != "x,y" {
		t.Fatalf("order %v", a.order)
	}
	x := a.defs["x"]
	if src[x.nameStart:x.nameEnd] != "x" || src[x.lineStart:x.lineEnd] != "let x = 1" || x.expr != "1" {
		t.Fatalf("x %+v", x)
	}
	if y := a.defs["y"]; y.expr != "x + z" {
		t.Fatalf("y expr %q", y.expr)
	}
	if len(a.undefined) != 1 || a.undefined[0].text != "z" {
		t.Fatalf("undefined %+v", a.undefined)
	}
	// The redefinition on the last line is a declaration but not a second def.
	if got := len(a.occurrences("x", true)); got != 3 {
		t.Fatalf("x occurrences %d", got)
	}
	if got := len(a.occurrences("x", false)); got != 1 {
		t.Fatalf("x references %d", got)
	}
}

func TestIdentAt(t *testing.T) {
	a := analyze("let ab = cd")
	for off, want := range map[int]string{4: "ab", 5: "ab", 6: "ab", 9: "cd", 11: "cd"} {
		tok, ok := a.identAt(off)
		if !ok || tok.text != want {
			t.Errorf("offset %d: %q %v", off, tok.text, ok)
		}
	}
	if _, ok := a.identAt(7); ok {
		t.Error("offset 7 is between tokens")
	}
}

func TestFormatLine(t *testing.T) {
	for in, want := range map[string]string{
		"let x=1   ":     "let x = 1",
		"  let  y =  a ": "let y = a",
		"x + y \t":       "x + y",
		"let":            "let",
	} {
		if got := formatLine(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestValidIdent(t *testing.T) {
	for s, want := range map[string]bool{"a": true, "_b2": true, "let": false, "2a": false, "a-b": false, "": false} {
		if validIdent(s) != want {
			t.Errorf("%q", s)
		}
	}
}

func TestRunRejectsUnknownFault(t *testing.T) {
	var stderr bytes.Buffer
	code := Run(t.Context(), []string{"--fault", "nope"}, nil, &bytes.Buffer{}, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), `unknown fault "nope"`) {
		t.Fatalf("code %d, stderr %s", code, stderr.String())
	}
}
