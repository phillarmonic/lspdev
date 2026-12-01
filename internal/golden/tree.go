// Package golden compares a workspace with a golden directory: every file
// the workspace should hold after an edit, laid out as in the workspace.
package golden

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"

	"github.com/phillarmonic/lspdev/internal/unidiff"
)

// Change is how one file of the workspace differs from the golden tree.
type Change string

const (
	// Modified files exist on both sides with different content.
	Modified Change = "modified"
	// Missing files are in the golden tree but not in the workspace: the
	// edit deleted or renamed them, or never created them.
	Missing Change = "missing"
	// Extra files are in the workspace but not in the golden tree.
	Extra Change = "extra"
)

// Mismatch is one file that differs.
type Mismatch struct {
	Path   string `json:"path"`
	Change Change `json:"change"`
	// Diff is the unified diff from the golden file to the workspace's.
	Diff string `json:"diff"`
}

// Compare reads the tree at dir and compares it with files, which maps
// slash-separated paths relative to the workspace root to content. A
// missing dir is an fs.ErrNotExist error.
func Compare(dir string, files map[string]string) ([]Mismatch, error) {
	want, err := Read(dir)
	if err != nil {
		return nil, err
	}
	var out []Mismatch
	for _, p := range slices.Sorted(maps.Keys(union(want, files))) {
		w, inWant := want[p]
		h, inHave := files[p]
		switch {
		case inWant && inHave && w != h:
			out = append(out, Mismatch{Path: p, Change: Modified, Diff: unidiff.Diff(path.Join("golden", p), path.Join("workspace", p), w, h)})
		case inWant && !inHave:
			out = append(out, Mismatch{Path: p, Change: Missing, Diff: unidiff.Diff(path.Join("golden", p), "/dev/null", w, "")})
		case !inWant && inHave:
			out = append(out, Mismatch{Path: p, Change: Extra, Diff: unidiff.Diff("/dev/null", path.Join("workspace", p), "", h)})
		}
	}
	return out, nil
}

// Read returns every regular file under dir, keyed by slash-separated
// path relative to dir.
func Read(dir string) (map[string]string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	out := map[string]string{}
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := root.ReadFile(p)
		out[p] = string(b)
		return err
	})
	return out, err
}

// Write makes the tree at dir hold exactly files: it writes each one and
// removes any other file, and any directory left empty.
func Write(dir string, files map[string]string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	old, err := Read(dir)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for p := range old {
		if _, keep := files[p]; keep {
			continue
		}
		if err := root.Remove(p); err != nil {
			return err
		}
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			if root.Remove(d) != nil { // not empty
				break
			}
		}
	}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if old[p] == files[p] && hasKey(old, p) {
			continue
		}
		if err := root.MkdirAll(path.Dir(p), 0o750); err != nil {
			return err
		}
		if err := root.WriteFile(p, []byte(files[p]), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// IsNotExist reports whether err says the golden tree does not exist.
func IsNotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }

func union(a, b map[string]string) map[string]string {
	out := maps.Clone(a)
	maps.Copy(out, b)
	return out
}

func hasKey(m map[string]string, k string) bool {
	_, ok := m[k]
	return ok
}
