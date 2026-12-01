package runner

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/fixture"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// maxMarkedBytes bounds the files whose markers are read when a
// workspace directory is copied. Larger files are copied as they are.
const maxMarkedBytes = 1 << 20

// workspace is one case's copy of the suite's workspace on disk, with
// markers stripped, and the markers themselves kept beside it.
type workspace struct {
	docs map[string]*fixture.Fixture
	// root confines every write to dir.
	root   *os.Root
	delims fixture.Delimiters
	dir    string
}

// newWorkspace writes the suite's workspace to a fresh temporary
// directory: workspace.dir first, then the inline files over it.
func newWorkspace(s *schema.Suite) (*workspace, error) {
	dir, err := os.MkdirTemp("", "lspdev-case-*")
	if err != nil {
		return nil, err
	}
	// The server may report paths with symlinks resolved, as macOS does
	// for its temporary directory, so the root is resolved up front.
	if resolved, rerr := filepath.EvalSymlinks(dir); rerr == nil {
		dir = resolved
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	w := &workspace{dir: dir, root: root, docs: map[string]*fixture.Fixture{}, delims: fixture.Delimiters{Open: s.Markers.Open, Close: s.Markers.Close}}
	if s.Workspace.Dir != "" {
		if err := w.copyDir(filepath.Join(s.Dir, filepath.FromSlash(s.Workspace.Dir))); err != nil {
			w.remove()
			return nil, err
		}
	}
	for name, text := range s.Workspace.Files {
		f, err := fixture.Parse(text, fixture.Options{File: name, Delimiters: w.delims})
		if err == nil {
			err = w.write(name, []byte(f.Text()))
		}
		if err != nil {
			w.remove()
			return nil, err
		}
		w.docs[name] = f
	}
	return w, nil
}

// copyDir copies the regular files under src. Reads go through an
// os.Root, so a symlink cannot lead the copy outside src.
func (w *workspace) copyDir(src string) error {
	from, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer func() { _ = from.Close() }()
	return fs.WalkDir(from.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || rel == "." || !d.Type().IsRegular() {
			return err
		}
		b, err := from.ReadFile(rel)
		if err != nil {
			return err
		}
		name := rel
		if len(b) <= maxMarkedBytes && utf8.Valid(b) {
			if f, err := fixture.Parse(string(b), fixture.Options{File: name, Delimiters: w.delims}); err == nil {
				w.docs[name] = f
				b = []byte(f.Text())
			}
		}
		return w.write(name, b)
	})
}

func (w *workspace) path(doc string) string {
	return filepath.Join(w.dir, filepath.FromSlash(path.Clean(doc)))
}

func (w *workspace) write(doc string, b []byte) error {
	name := path.Clean(doc)
	if dir := path.Dir(name); dir != "." {
		if err := w.root.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	}
	return w.root.WriteFile(name, b, 0o600)
}

func (w *workspace) remove() {
	_ = w.root.Close()
	_ = os.RemoveAll(w.dir)
}

// uri is a document's URI as the server sees it.
func (w *workspace) uri(doc string) string { return session.FileURI(w.path(doc)) }

// fixture returns the document's text and markers as the case knows them
// now. A document without markers resolves only anchors and explicit
// positions.
func (w *workspace) fixture(doc string) (*fixture.Fixture, error) {
	if f, ok := w.docs[doc]; ok {
		return f, nil
	}
	b, err := os.ReadFile(w.path(doc)) // #nosec G304 -- a document inside the case's own workspace
	if err != nil {
		return nil, fmt.Errorf("%s is not in the workspace", doc)
	}
	f := fixture.Plain(string(b))
	w.docs[doc] = f
	return f, nil
}

// position resolves a position reference in the document, in enc.
func (w *workspace) position(doc string, ref schema.PositionRef, enc document.Encoding) (document.Position, error) {
	f, err := w.fixture(doc)
	if err != nil {
		return document.Position{}, err
	}
	p, err := ref.Resolve(f, enc)
	if err != nil {
		return p, fmt.Errorf("%s: %w", doc, err)
	}
	return p, nil
}

// rangeOf resolves a range reference in the document, in enc.
func (w *workspace) rangeOf(doc string, ref schema.RangeRef, enc document.Encoding) (document.Range, error) {
	f, err := w.fixture(doc)
	if err != nil {
		return document.Range{}, err
	}
	r, err := ref.Resolve(f, enc)
	if err != nil {
		return r, fmt.Errorf("%s: %w", doc, err)
	}
	return r, nil
}

// texts reads every UTF-8 file in the workspace from disk, keyed by its
// slash-separated path.
func (w *workspace) texts() (map[string]string, error) {
	out := map[string]string{}
	err := fs.WalkDir(w.root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := w.root.ReadFile(rel)
		if err == nil && utf8.Valid(b) {
			out[rel] = string(b)
		}
		return err
	})
	return out, err
}

// rel is the workspace path of a file URI, or false when the URI is
// outside the workspace.
func (w *workspace) rel(uri string) (string, bool) {
	p, err := document.URIToPath(uri)
	if err != nil {
		return "", false
	}
	r, err := filepath.Rel(w.dir, p)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(r), true
}
