// Package assert evaluates scenario assertions against a step's result:
// generic matchers on JSON values, LSP-aware matchers that understand
// hovers, diagnostics, locations, completion items, and symbols, and
// golden files that a run can update. Every failure carries a message and,
// where it helps, a readable diff.
package assert

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"strings"

	"github.com/phillarmonic/lspdev/internal/unidiff"
)

// Result is the outcome of one assertion.
type Result struct {
	Expected any    `json:"expected,omitzero"`
	Actual   any    `json:"actual,omitzero"`
	Matcher  string `json:"matcher"`
	Path     string `json:"path,omitzero"`
	// Message says in one line why the assertion failed, or what an
	// update wrote.
	Message string `json:"message,omitzero"`
	// Diff shows expected against actual over several lines.
	Diff    string `json:"diff,omitzero"`
	Passed  bool   `json:"passed"`
	Updated bool   `json:"updated,omitzero"`
}

// String is the result as a report prints it.
//
//	equals $.contents.value: values differ
//	  --- expected
//	  +++ actual
//	  ...
func (r Result) String() string {
	var b strings.Builder
	b.WriteString(r.Matcher)
	if r.Path != "" {
		b.WriteString(" " + r.Path)
	}
	switch {
	case r.Passed && r.Message == "":
		b.WriteString(": ok")
	case r.Message != "":
		b.WriteString(": " + r.Message)
	}
	if r.Diff != "" {
		for line := range strings.Lines(strings.TrimRight(r.Diff, "\n")) {
			b.WriteString("\n  " + strings.TrimRight(line, "\n"))
		}
	}
	return b.String()
}

func pass(matcher, path string) Result { return Result{Matcher: matcher, Path: path, Passed: true} }

func fail(matcher, path, format string, args ...any) Result {
	return Result{Matcher: matcher, Path: path, Message: fmt.Sprintf(format, args...)}
}

// pretty renders a value as indented JSON with sorted keys: the form
// diffs and golden files use.
func pretty(v any) string {
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return fmt.Sprint(v)
	}
	val := jsontext.Value(b)
	if err := val.Indent(jsontext.WithIndent("  ")); err != nil {
		return string(b)
	}
	return string(val) + "\n"
}

// compact renders a value as one line of JSON with sorted keys.
func compact(v any) string {
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func equalJSON(a, b any) bool { return compact(a) == compact(b) }

// jsonDiff is a unified diff of two values as pretty JSON.
func jsonDiff(expected, actual any) string {
	return unidiff.Diff("expected", "actual", pretty(expected), pretty(actual))
}

// decodeRaw reads a raw JSON value from a suite into the plain data
// model results use.
func decodeRaw(raw jsontext.Value) (any, error) {
	var v any
	err := json.Unmarshal(raw, &v)
	return v, err
}

// bullets lists lines under a heading for a diff.
func bullets(heading string, lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(heading + ":\n")
	for _, l := range lines {
		b.WriteString("  - " + l + "\n")
	}
	return b.String()
}
