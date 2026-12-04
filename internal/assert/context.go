package assert

import (
	"time"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// Docs resolves a suite's document references against the live session:
// URIs as the server sees them, and positions and ranges in the position
// encoding the server negotiated.
type Docs interface {
	URI(doc string) string
	Position(doc string, ref schema.PositionRef) (document.Position, error)
	Range(doc string, ref schema.RangeRef) (document.Range, error)
	// Text is the document's current content in the workspace.
	Text(doc string) (string, error)
	// Files is every file in the workspace now, keyed by its path
	// relative to the workspace root.
	Files() (map[string]string, error)
}

// PositionMarker is what a Docs also implements when it can say whether a
// marker name is a {|name} position rather than a {[name} ... {name]}
// range, so a failed range assertion can name that mistake.
type PositionMarker interface {
	IsPosition(doc, name string) bool
}

// Context is everything an assertion may look at.
type Context struct {
	// Result is the step's result, decoded into maps, slices, strings,
	// float64s, bools, and nil.
	Result any
	Docs   Docs
	// Doc is the document the step's operation named, if any.
	Doc string
	// Dir is the directory golden paths are relative to.
	Dir string
	// Violations are the conformance violations the step's messages
	// caused.
	Violations []engine.Violation
	// Duration is how long the step took.
	Duration time.Duration
	// Update rewrites golden files that are missing or differ, instead of
	// failing.
	Update bool
}
