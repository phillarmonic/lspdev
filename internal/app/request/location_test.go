package request

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/phillarmonic/lspdev/internal/document"
)

func TestParseLocation(t *testing.T) {
	tests := map[string]Location{
		"main.lab:2:13":         {File: "main.lab", Start: Point{2, 13}, End: Point{2, 13}},
		"a/b.go:1:1-3:4":        {File: "a/b.go", Start: Point{1, 1}, End: Point{3, 4}},
		`C:\w\x.lab:4:2`:        {File: `C:\w\x.lab`, Start: Point{4, 2}, End: Point{4, 2}},
		"main.lab#use":          {File: "main.lab", Marker: "use"},
		"dir/with#hash.lab#m.1": {File: "dir/with#hash.lab", Marker: "m.1"},
	}
	for in, want := range tests {
		got, err := ParseLocation(in)
		if err != nil || got != want {
			t.Errorf("ParseLocation(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"main.lab", "main.lab:0:1", "main.lab:2", "main.lab:3:1-2:1", "main.lab:x:1"} {
		if _, err := ParseLocation(bad); err == nil {
			t.Errorf("ParseLocation(%q) accepted", bad)
		}
	}
}

func TestColumnsCountCharacters(t *testing.T) {
	p := filepath.Join(t.TempDir(), "u.lab")
	if err := os.WriteFile(p, []byte("let 𝄞 = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := LoadDoc(p, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if d.Language != "lab" {
		t.Fatalf("language = %q", d.Language)
	}
	loc := Location{File: p, Start: Point{1, 6}, End: Point{1, 6}} // the space after the clef
	want := map[document.Encoding]uint32{document.UTF8: 8, document.UTF16: 6, document.UTF32: 5}
	for enc, ch := range want {
		r, err := d.Range(loc, enc)
		if err != nil || r.Start.Character != ch {
			t.Errorf("%s: %+v, %v; want character %d", enc, r, err, ch)
		}
	}
	if _, err := d.Range(Location{File: p, Start: Point{3, 1}, End: Point{3, 1}}, document.UTF16); err == nil {
		t.Error("a line past the end was accepted")
	}
}
