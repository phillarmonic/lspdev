// Package diff compares two interface snapshots and classifies every
// difference by what it means for an editor that relied on the old one.
package diff

import "slices"

// Category is what happened at a path.
type Category string

// Categories.
const (
	Addition Category = "addition"
	Removal  Category = "removal"
	Change   Category = "change"
)

// Severity is how a change affects a client of the server.
type Severity string

// Severities, from least to most serious.
const (
	// Metadata changes describe the server without changing what it
	// does, such as its name.
	Metadata Severity = "metadata"
	// Additive changes give clients more: a new provider, a new trigger
	// character.
	Additive Severity = "additive"
	// Breaking changes take something away or change its meaning: a
	// removed provider, a reordered token legend.
	Breaking Severity = "breaking"
	// Unknown changes cannot be judged, such as snapshots taken as
	// different LSP versions.
	Unknown Severity = "unknown"
)

// Rank orders severities, Metadata lowest.
func (s Severity) Rank() int {
	return slices.Index([]Severity{Metadata, Additive, Breaking, Unknown}, s) + 1
}

// Verdict sums up a comparison.
type Verdict string

// Verdicts.
const (
	Equal   Verdict = "equal"
	Changed Verdict = "changed"
	// Indeterminate means a snapshot was incomplete, so equality cannot
	// be proven.
	Indeterminate Verdict = "indeterminate"
)

// Item is one difference.
type Item struct {
	Before any `json:"before,omitzero"`
	After  any `json:"after,omitzero"`
	// Path is a JSON pointer into the snapshot, such as
	// /capabilities/hoverProvider.
	Path      string   `json:"path"`
	Category  Category `json:"category"`
	Severity  Severity `json:"severity"`
	Rationale string   `json:"rationale"`
}

// Result is a comparison.
type Result struct {
	Verdict Verdict `json:"verdict"`
	Items   []Item  `json:"changes"`
}
