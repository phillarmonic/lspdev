package schema

import (
	"os"
	"path/filepath"

	"github.com/phillarmonic/lspdev/internal/fixture"
)

// maxDocBytes bounds a workspace document read at load time.
const maxDocBytes = 1 << 20

// docs knows the suite's documents and their markers as written, so a
// step's marker or anchor can be checked before any server starts.
type docs struct {
	s      *Suite
	parsed map[string]*fixture.Fixture
	delims fixture.Delimiters
	root   string
	issues []Issue
	dirOK  bool
}

func newDocs(s *Suite) *docs {
	d := &docs{s: s, parsed: map[string]*fixture.Fixture{}, delims: fixture.Delimiters{Open: s.Markers.Open, Close: s.Markers.Close}}
	if s.Workspace.Dir != "" && s.Dir != "" {
		d.root = filepath.Join(s.Dir, filepath.FromSlash(s.Workspace.Dir))
		info, err := os.Stat(d.root)
		d.dirOK = err == nil && info.IsDir()
	}
	for _, name := range sortedKeys(s.Workspace.Files) {
		if f, ok := d.parse(joinPointer("/workspace/files", name), name, s.Workspace.Files[name]); ok {
			d.parsed[name] = f
		}
	}
	return d
}

func (d *docs) parse(p, name, text string) (*fixture.Fixture, bool) {
	f, err := fixture.Parse(text, fixture.Options{File: name, Delimiters: d.delims})
	if err != nil {
		d.issues = append(d.issues, Issue{Path: p, Message: err.Error()})
		return nil, false
	}
	return f, true
}

// exists reports whether doc is a workspace document. A document that
// can only be in workspace.dir counts as existing when the directory
// cannot be read, as for a suite loaded from bytes.
func (d *docs) exists(doc string) bool {
	if _, ok := d.s.Workspace.Files[doc]; ok {
		return true
	}
	if d.s.Workspace.Dir == "" {
		return false
	}
	if !d.dirOK {
		return true
	}
	info, err := os.Stat(filepath.Join(d.root, filepath.FromSlash(doc)))
	return err == nil && info.Mode().IsRegular()
}

// initial returns the document's markers as written, or nil when they
// cannot be known at load time.
func (d *docs) initial(doc string) *fixture.Fixture {
	if f, ok := d.parsed[doc]; ok {
		return f
	}
	if _, inline := d.s.Workspace.Files[doc]; inline || !d.dirOK {
		return nil
	}
	path := filepath.Join(d.root, filepath.FromSlash(doc))
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxDocBytes {
		return nil
	}
	b, err := os.ReadFile(path) // #nosec G304 -- a workspace document the suite names
	if err != nil {
		return nil
	}
	f, _ := d.parse(joinPointer("/workspace/dir", doc), doc, string(b))
	d.parsed[doc] = f
	return f
}

// start begins a case: every document is as written.
func (d *docs) start() *docState {
	return &docState{d: d, current: map[string]*fixture.Fixture{}, known: map[string]bool{}}
}

// docState follows one case's documents through change steps.
type docState struct {
	d       *docs
	current map[string]*fixture.Fixture
	known   map[string]bool
}

// get returns the document's markers at this point of the case, or nil
// when they cannot be known.
func (s *docState) get(doc string) *fixture.Fixture {
	if s.known[doc] {
		return s.current[doc]
	}
	return s.d.initial(doc)
}

// set records a change step's new text, or nil after edits lspdev does
// not replay at load time.
func (s *docState) set(doc string, f *fixture.Fixture) {
	s.known[doc], s.current[doc] = true, f
}
