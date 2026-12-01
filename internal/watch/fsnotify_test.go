package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFSReportsWritesInNewDirectories(t *testing.T) {
	root := t.TempDir()
	f, err := OpenFS([]string{root}, NewMatcher(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := os.Mkdir(filepath.Join(root, "pkg"), 0o750); err != nil {
		t.Fatal(err)
	}
	// The new directory is watched once its create event is seen.
	deadline := time.After(5 * time.Second)
	wrote := false
	for {
		select {
		case ev := <-f.Events():
			if ev.Path == filepath.Join("pkg", "a.go") {
				return
			}
			if !wrote && ev.Path == "pkg" {
				wrote = true
				if err := os.WriteFile(filepath.Join(root, "pkg", "a.go"), []byte("package pkg\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		case err := <-f.Errors():
			t.Fatal(err)
		case <-deadline:
			t.Fatal("no event for pkg/a.go")
		}
	}
}
