package fixture

import (
	"fmt"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Problem names what is wrong with a marker.
type Problem string

// Marker problems.
const (
	// Malformed: an opening that starts a marker but does not finish one,
	// such as "{|" with no name or no closing delimiter.
	Malformed Problem = "malformed marker"
	// Duplicate: a name used twice.
	Duplicate Problem = "duplicate marker name"
	// Unclosed: a range start with no matching end.
	Unclosed Problem = "unclosed range"
	// Unknown: a range end with no matching start.
	Unknown Problem = "range end without a start"
	// SplitLineBreak: a marker between the CR and LF of a CRLF, where no
	// LSP position can point.
	SplitLineBreak Problem = "marker splits a CRLF line break"
	// SplitCodePoint: a marker inside a multi-byte character once the
	// markers are stripped, which happens only with invalid UTF-8 around it.
	SplitCodePoint Problem = "marker splits a code point"
)

// MarkerError reports a bad marker in a fixture. It is a usage error: the
// fixture, not the server, is wrong.
type MarkerError struct {
	File    string
	Marker  string
	Problem Problem
	// Line and Column are 1-based, in the annotated source, with the column
	// counted in Unicode code points.
	Line   int
	Column int
}

func (e *MarkerError) Error() string {
	file := e.File
	if file == "" {
		file = "<fixture>"
	}
	return fmt.Sprintf("%s:%d:%d: %s %s", file, e.Line, e.Column, e.Problem, e.Marker)
}

// ExitClass makes a marker error exit with the usage class.
func (e *MarkerError) ExitClass() int { return errclass.ExitUsage }

// ResolveError reports an anchor or explicit position that does not
// address the text.
type ResolveError struct {
	Err    error
	Detail string
}

func (e *ResolveError) Error() string {
	switch {
	case e.Err != nil && e.Detail == "":
		return e.Err.Error()
	case e.Err != nil:
		return e.Detail + ": " + e.Err.Error()
	}
	return e.Detail
}

func (e *ResolveError) Unwrap() error { return e.Err }

// ExitClass makes a resolve error exit with the usage class.
func (e *ResolveError) ExitClass() int { return errclass.ExitUsage }
