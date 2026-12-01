package check

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.lab", "let x = 1\n")
	write(t, dir, "b.ts", "let {|here}y = 2\n")
	write(t, dir, "c.bin", "\x00\x01")
	write(t, dir, ".git/config", "[core]\n")
	write(t, dir, "node_modules/m/index.js", "x\n")
	write(t, dir, "sub/d.lab", "y\n")
	files, skipped, err := loadFiles(dir, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || skipped != 1 {
		t.Fatalf("files %d, skipped %d", len(files), skipped)
	}
	ts := files[1]
	if ts.Language != "typescript" || ts.Text != "let y = 2\n" {
		t.Fatalf("b.ts = %+v", ts)
	}
	if got := ts.markerPositions(document.UTF16)["here"]; got != (document.Position{Character: 4}) {
		t.Fatalf("marker at %+v", got)
	}
	files, _, err = loadFiles(dir, []string{"sub/*.lab"}, 10)
	if err != nil || len(files) != 1 || filepath.Base(files[0].Path) != "d.lab" {
		t.Fatalf("include: %v %+v", err, files)
	}
	if _, _, err := loadFiles(dir, []string{"*.none"}, 10); errclass.ExitCode(err) != errclass.ExitUsage {
		t.Fatalf("no match: %v", err)
	}
	if _, _, err := loadFiles(filepath.Join(dir, "a.lab"), nil, 10); errclass.ExitCode(err) != errclass.ExitUsage {
		t.Fatalf("not a directory: %v", err)
	}
}
