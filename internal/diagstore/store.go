// Package diagstore keeps the diagnostics a server reported, per document,
// whether they arrived by push (textDocument/publishDiagnostics) or by
// pull (textDocument/diagnostic, workspace/diagnostic), and decides when
// they have settled.
package diagstore

import (
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// Source says how an entry's diagnostics last arrived.
type Source string

// Sources.
const (
	Push      Source = "push"
	Pull      Source = "pull"
	Workspace Source = "workspace"
)

// Entry is what the store knows about one document's diagnostics.
type Entry struct {
	// Version is the document version the diagnostics belong to: the
	// version a push named, the version a workspace report named, or the
	// version that was open when a pull was sent. Nil when unknown.
	Version *int32 `json:"version,omitzero"`
	// Updated is when the diagnostics last changed or were confirmed
	// unchanged.
	Updated     time.Time           `json:"updated"`
	URI         string              `json:"uri"`
	Source      Source              `json:"source"`
	ResultID    string              `json:"resultId,omitzero"`
	Diagnostics []lsp318.Diagnostic `json:"diagnostics"`
	// Reports counts every report for the document: pushes, full pulls,
	// and unchanged pulls.
	Reports int `json:"reports"`
	// Unchanged counts the pull reports that said "unchanged".
	Unchanged int `json:"unchanged"`
}

// Store holds diagnostics by URI. It is safe for concurrent use.
type Store struct {
	lastChange time.Time
	entries    map[string]*Entry
	work       map[string]bool
	// changed is closed and replaced on every change, waking Settle.
	changed chan struct{}
	mu      sync.Mutex
}

// New returns an empty store. Its quiet period starts now.
func New() *Store {
	return &Store{
		entries:    map[string]*Entry{},
		work:       map[string]bool{},
		changed:    make(chan struct{}),
		lastChange: time.Now(),
	}
}

// touchLocked records a change and wakes every waiter.
func (s *Store) touchLocked() {
	s.lastChange = time.Now()
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *Store) entryLocked(uri string) *Entry {
	e, ok := s.entries[uri]
	if !ok {
		e = &Entry{URI: uri}
		s.entries[uri] = e
	}
	return e
}

// Publish records a textDocument/publishDiagnostics notification. A push
// replaces the document's diagnostics, and an empty list clears them.
func (s *Store) Publish(p lsp318.PublishDiagnosticsParams) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entryLocked(string(p.URI))
	e.Diagnostics = nonNil(p.Diagnostics)
	e.Version = p.Version
	e.Source, e.ResultID = Push, ""
	e.Reports++
	e.Updated = time.Now()
	s.touchLocked()
}

// Get returns one document's entry.
func (s *Store) Get(uri string) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[uri]
	if !ok {
		return Entry{}, false
	}
	return clone(e), true
}

// All returns every entry, sorted by URI.
func (s *Store) All() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Entry, 0, len(s.entries))
	for _, uri := range slices.Sorted(maps.Keys(s.entries)) {
		out = append(out, clone(s.entries[uri]))
	}
	return out
}

// BeginWork marks a work-done progress token as running. Settle waits for
// every running token to end, because a server indexing in the
// background is likely to publish again.
func (s *Store) BeginWork(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.work[token] = true
	s.touchLocked()
}

// EndWork marks a work-done progress token as finished.
func (s *Store) EndWork(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.work[token] {
		delete(s.work, token)
		s.touchLocked()
	}
}

func clone(e *Entry) Entry {
	c := *e
	c.Diagnostics = slices.Clone(e.Diagnostics)
	if e.Version != nil {
		v := *e.Version
		c.Version = &v
	}
	return c
}

func nonNil(d []lsp318.Diagnostic) []lsp318.Diagnostic {
	if d == nil {
		return []lsp318.Diagnostic{}
	}
	return slices.Clone(d)
}
