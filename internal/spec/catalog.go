// Package spec holds the catalog of normative requirements extracted from the
// LSP specification text. Conformance rules cite entries by ID.
package spec

import (
	"embed"
	json "encoding/json/v2"
	"fmt"
)

//go:generate go run ./cmd/reqgen -spec-root ${LSPDEV_SPEC_ROOT} -out requirements

//go:embed requirements/3.17.json requirements/3.18.json
var catalogs embed.FS

// Keyword is the normalized RFC 2119 keyword of a requirement.
type Keyword string

// Keywords, strongest first.
const (
	MustNot   Keyword = "MUST_NOT"
	Must      Keyword = "MUST"
	ShouldNot Keyword = "SHOULD_NOT"
	Should    Keyword = "SHOULD"
	May       Keyword = "MAY"
)

// Severity is how a violation of a requirement is reported.
type Severity string

// Severities derived from the keyword.
const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
)

// SeverityOf maps a keyword to its severity: MUST and MUST NOT are errors,
// SHOULD and SHOULD NOT are warnings, MAY is informational.
func SeverityOf(k Keyword) Severity {
	switch k {
	case Must, MustNot:
		return SeverityError
	case Should, ShouldNot:
		return SeverityWarning
	}
	return SeverityInfo
}

// Requirement is one normative sentence of the specification.
type Requirement struct {
	// ID is stable across regenerations of the same upstream text, for
	// example "3.17/shutdown/MUST-001".
	ID       string   `json:"id"`
	Keyword  Keyword  `json:"keyword"`
	Severity Severity `json:"severity"`
	// Anchor is the heading anchor the sentence sits under; the spec page
	// links to it as #<anchor>.
	Anchor string `json:"anchor"`
	// Section is the heading text for Anchor.
	Section string `json:"section"`
	// File is the upstream file the sentence came from, relative to the
	// repository root.
	File string `json:"file"`
	Text string `json:"text"`
}

// Source names the upstream text a catalog was generated from.
type Source struct {
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
	License    string `json:"license"`
}

// Catalog is every requirement of one specification version, in document order.
type Catalog struct {
	Version      string        `json:"version"`
	Source       Source        `json:"source"`
	Requirements []Requirement `json:"requirements"`
}

// Load returns the embedded catalog for version.
func Load(version string) (*Catalog, error) {
	b, err := catalogs.ReadFile("requirements/" + version + ".json")
	if err != nil {
		return nil, fmt.Errorf("no requirement catalog for LSP version %q", version)
	}
	var c Catalog
	if err := json.Unmarshal(b, &c, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("requirement catalog %s: %w", version, err)
	}
	return &c, nil
}

// Lookup returns the requirement with id, if present.
func (c *Catalog) Lookup(id string) (Requirement, bool) {
	for _, r := range c.Requirements {
		if r.ID == id {
			return r, true
		}
	}
	return Requirement{}, false
}
