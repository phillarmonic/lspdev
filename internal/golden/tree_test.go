package golden

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteThenCompare(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "after")
	files := map[string]string{"main.lab": "let x = 1\n", "lib/defs.lab": "let y = 2\n"}
	if _, err := Compare(dir, files); !IsNotExist(err) {
		t.Fatalf("missing tree: %v", err)
	}
	if err := Write(dir, files); err != nil {
		t.Fatal(err)
	}
	if got, err := Compare(dir, files); err != nil || len(got) != 0 {
		t.Fatalf("after write: %v %+v", err, got)
	}
	changed := map[string]string{"main.lab": "let x = 2\n", "new.lab": "let z = 3\n"}
	got, err := Compare(dir, changed)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Change{"main.lab": Modified, "lib/defs.lab": Missing, "new.lab": Extra}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for _, m := range got {
		if want[m.Path] != m.Change || m.Diff == "" {
			t.Errorf("%s: %s, diff %q", m.Path, m.Change, m.Diff)
		}
	}
	if !strings.Contains(got[1].Diff, "--- golden/main.lab\n+++ workspace/main.lab\n") || !strings.Contains(got[1].Diff, "-let x = 1\n+let x = 2\n") {
		t.Errorf("diff:\n%s", got[1].Diff)
	}
	// Writing again leaves exactly the new tree, with the emptied
	// directory gone.
	if err = Write(dir, changed); err != nil {
		t.Fatal(err)
	}
	have, err := Read(dir)
	if err != nil || len(have) != 2 || have["new.lab"] != "let z = 3\n" {
		t.Fatalf("rewritten tree: %v %v", have, err)
	}
	if _, err := Read(filepath.Join(dir, "lib")); !IsNotExist(err) {
		t.Errorf("empty directory kept: %v", err)
	}
}
