package workspace

import (
	"maps"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/document"
)

// file is one workspace file. Open files carry the version the client
// announced; others are on disk only.
type file struct {
	doc  *document.Document
	open bool
}

// Workspace holds files by URI.
type Workspace struct {
	files map[string]file
	enc   document.Encoding
}

// New returns an empty workspace that reads positions in enc.
func New(enc document.Encoding) *Workspace {
	return &Workspace{files: map[string]file{}, enc: enc}
}

// Put stores a file that is not open in the editor.
func (w *Workspace) Put(uri, content string) {
	w.files[uri] = file{doc: document.New(uri, "", 0, content, w.enc)}
}

// Open stores a file as open at version.
func (w *Workspace) Open(uri, languageID string, version int32, content string) {
	w.files[uri] = file{doc: document.New(uri, languageID, version, content, w.enc), open: true}
}

// Content returns a file's content.
func (w *Workspace) Content(uri string) (string, bool) {
	f, ok := w.files[uri]
	if !ok {
		return "", false
	}
	return f.doc.Content(), true
}

// Version returns an open file's version.
func (w *Workspace) Version(uri string) (int32, bool) {
	f, ok := w.files[uri]
	if !ok || !f.open {
		return 0, false
	}
	return f.doc.Version, true
}

// Files lists every URI, sorted.
func (w *Workspace) Files() []string { return slices.Sorted(maps.Keys(w.files)) }

// Snapshot returns every file's content keyed by URI.
func (w *Workspace) Snapshot() map[string]string {
	out := make(map[string]string, len(w.files))
	for uri, f := range w.files {
		out[uri] = f.doc.Content()
	}
	return out
}

func (w *Workspace) clone() *Workspace {
	c := &Workspace{files: make(map[string]file, len(w.files)), enc: w.enc}
	for uri, f := range w.files {
		c.files[uri] = file{doc: f.doc.Clone(), open: f.open}
	}
	return c
}

// under lists the files inside folder uri.
func (w *Workspace) under(uri string) []string {
	prefix := strings.TrimSuffix(uri, "/") + "/"
	var out []string
	for u := range w.files {
		if strings.HasPrefix(u, prefix) {
			out = append(out, u)
		}
	}
	slices.Sort(out)
	return out
}
