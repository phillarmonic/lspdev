package engine

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"sync"
)

// Factory makes a fresh rule for one session.
type Factory func() Rule

// Registry holds rule factories by ID.
type Registry struct {
	rules map[string]Factory
	mu    sync.RWMutex
}

// Default is the registry rule families add themselves to from init.
var Default = NewRegistry()

var idPattern = regexp.MustCompile(`^LSP-[A-Z]+-\d{3}$`)

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{rules: map[string]Factory{}} }

// Register adds a rule. It panics on a malformed ID, a rule without a
// version or section, or a duplicate ID: these are programming errors in a
// rule family, caught by its tests.
func (r *Registry) Register(f Factory) {
	m := f().Meta()
	switch {
	case !idPattern.MatchString(m.ID):
		panic(fmt.Sprintf("conformance rule id %q does not match LSP-<FAMILY>-<NNN>", m.ID))
	case len(m.Versions) == 0:
		panic(fmt.Sprintf("conformance rule %s names no LSP version", m.ID))
	case m.Section == "":
		panic(fmt.Sprintf("conformance rule %s cites no section", m.ID))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.rules[m.ID]; dup {
		panic(fmt.Sprintf("conformance rule %s registered twice", m.ID))
	}
	r.rules[m.ID] = f
}

// Metas lists every rule, sorted by ID. An empty version lists all of
// them; otherwise only the rules that apply to version.
func (r *Registry) Metas(version string) []Meta {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Meta, 0, len(r.rules))
	for _, f := range r.rules {
		if m := f().Meta(); version == "" || m.AppliesTo(version) {
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b Meta) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// instantiate makes fresh rules for version, sorted by ID.
func (r *Registry) instantiate(version string) []Rule {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Rule, 0, len(r.rules))
	for _, f := range r.rules {
		if rule := f(); rule.Meta().AppliesTo(version) {
			out = append(out, rule)
		}
	}
	slices.SortFunc(out, func(a, b Rule) int { return cmp.Compare(a.Meta().ID, b.Meta().ID) })
	return out
}
