// Package engine judges an LSP session against conformance rules. It
// watches every frame through a jsonrpc tap, keeps the session and
// document state rules need, and collects spec-cited violations into a
// report that renders as text, JSON, or SARIF.
package engine

import (
	"slices"

	"github.com/phillarmonic/lspdev/internal/spec"
)

// Severity is how a violation is reported, derived from the spec wording.
type Severity = spec.Severity

// Severities, strongest first.
const (
	SeverityError   = spec.SeverityError
	SeverityWarning = spec.SeverityWarning
	SeverityInfo    = spec.SeverityInfo
)

// Meta describes a rule: what it checks and where the specification says
// so.
type Meta struct {
	// ID is stable and family-prefixed, such as LSP-LIFE-001.
	ID    string `json:"id"`
	Title string `json:"title"`
	// Severity follows the cited wording: MUST is an error, SHOULD a
	// warning, MAY info.
	Severity Severity `json:"severity"`
	// Versions lists the LSP versions the rule applies to. A rule never
	// runs in a session for any other version.
	Versions []string `json:"versions"`
	// Section is the heading anchor of the cited section, such as
	// "shutdown".
	Section string `json:"section"`
	// Requirements are requirement catalog IDs, such as
	// "3.17/shutdown/MUST-001", one per version where the text exists.
	Requirements []string `json:"requirements,omitzero"`
}

// AppliesTo reports whether the rule runs for version.
func (m Meta) AppliesTo(version string) bool { return slices.Contains(m.Versions, version) }

// Citation is the spec URL for the rule's section in version.
func (m Meta) Citation(version string) string {
	return "https://microsoft.github.io/language-server-protocol/specifications/lsp/" + version + "/specification/#" + m.Section
}

// Rule checks one requirement. The engine makes a fresh rule for every
// session, so a rule may keep state between observations.
type Rule interface {
	Meta() Meta
	// Check sees every frame in the order the connection saw it, with
	// the session state already updated for that frame.
	Check(o *Observation)
}

// Finisher is a rule that also judges the session as a whole once it
// ends, such as a request that never got a response.
type Finisher interface {
	Finish(f *Finish)
}
