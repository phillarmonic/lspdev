package assert

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	json "encoding/json/v2"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonpath"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// Eval runs one assertion. The suite was validated at load, so a matcher
// that cannot be evaluated, such as one whose marker no longer resolves,
// fails with a message rather than passing.
func Eval(a *schema.Assertion, ctx *Context) Result {
	m := a.Matcher()
	switch m {
	case "equals":
		return evalEquals(a, ctx)
	case "subset", "contains", "matches", "exists", "count":
		return evalValue(m, a, ctx)
	case "golden":
		return evalGolden(a, ctx)
	case "schema":
		return evalSchema(a, ctx)
	case "range":
		return evalRange(a, ctx)
	case "latency":
		return evalLatency(a.Latency, ctx)
	case "no_violations":
		return evalNoViolations(ctx)
	case "text":
		return evalText(a.Text, ctx)
	case "diagnostics":
		return evalDiagnostics(a.Diagnostics, ctx)
	case "locations":
		return evalLocations(a.Locations, ctx)
	case "labels":
		return evalLabels(a.Labels, ctx)
	case "symbols":
		return evalSymbols(a.Symbols, ctx)
	case "files":
		return evalFiles(a.Files, ctx)
	case "after":
		return evalAfter(a.After, ctx)
	}
	return fail("assertion", "", "needs exactly one matcher")
}

// at reads the value at a path. A wild path gives the list of matches; a
// plain path that matches nothing is an error.
func at(doc any, path string) (any, error) {
	p, err := jsonpath.Parse(path)
	if err != nil {
		return nil, err
	}
	got := p.Select(doc)
	if p.Wild() {
		if got == nil {
			got = []any{}
		}
		return got, nil
	}
	if len(got) == 0 {
		return nil, fmt.Errorf("%s does not exist in the result", p)
	}
	return got[0], nil
}

// prune removes the ignored paths from a value.
func prune(v any, ignore []string) any {
	for _, ig := range ignore {
		if p, err := jsonpath.Parse(ig); err == nil {
			v = p.Remove(v)
		}
	}
	return v
}

func evalEquals(a *schema.Assertion, ctx *Context) Result {
	actual, err := at(ctx.Result, a.Path)
	if err != nil {
		return fail("equals", a.Path, "%v", err)
	}
	expected, err := decodeRaw(a.Equals)
	if err != nil {
		return fail("equals", a.Path, "the expected value: %v", err)
	}
	expected, actual = prune(expected, a.Ignore), prune(actual, a.Ignore)
	r := Result{Matcher: "equals", Path: a.Path, Expected: expected, Actual: actual, Passed: equalJSON(expected, actual)}
	if !r.Passed {
		r.Message = "values differ"
		r.Diff = jsonDiff(expected, actual)
	}
	return r
}

func evalValue(m string, a *schema.Assertion, ctx *Context) Result {
	p, err := jsonpath.Parse(a.Path)
	if err != nil {
		return fail(m, a.Path, "%v", err)
	}
	if m == "exists" {
		found := len(p.Select(ctx.Result)) > 0
		if found == *a.Exists {
			return pass(m, a.Path)
		}
		if found {
			return fail(m, a.Path, "%s exists, and should not", p)
		}
		return fail(m, a.Path, "%s does not exist", p)
	}
	actual, err := at(ctx.Result, a.Path)
	if err != nil {
		return fail(m, a.Path, "%v", err)
	}
	r := Result{Matcher: m, Path: a.Path, Actual: actual}
	switch m {
	case "subset":
		expected, err := decodeRaw(a.Subset)
		if err != nil {
			return fail(m, a.Path, "the expected value: %v", err)
		}
		r.Expected = expected
		if why := subset(expected, actual, "$"); why != "" {
			r.Message, r.Diff = why, jsonDiff(expected, actual)
			return r
		}
	case "contains":
		needle, err := decodeRaw(a.Contains)
		if err != nil {
			return fail(m, a.Path, "the expected value: %v", err)
		}
		r.Expected = needle
		ok, err := contains(actual, needle)
		switch {
		case err != nil:
			r.Message = err.Error()
			return r
		case !ok:
			r.Message = compact(needle) + " is not in the value"
			r.Diff = pretty(actual)
			return r
		}
	case "matches":
		r.Expected = a.Matches
		s, ok := actual.(string)
		if !ok {
			r.Message = fmt.Sprintf("the value is %s, not a string", kindOf(actual))
			return r
		}
		re, err := regexp.Compile(a.Matches)
		if err != nil {
			r.Message = err.Error()
			return r
		}
		if !re.MatchString(s) {
			r.Message = fmt.Sprintf("%q does not match /%s/", s, a.Matches)
			return r
		}
	case "count":
		r.Expected = *a.Count
		n, ok := size(actual)
		if !ok {
			r.Message = fmt.Sprintf("the value is %s, which has no size", kindOf(actual))
			return r
		}
		if n != *a.Count {
			r.Message = fmt.Sprintf("expected %d, got %d", *a.Count, n)
			r.Diff = pretty(actual)
			return r
		}
	}
	r.Passed = true
	return r
}

func size(v any) (int, bool) {
	switch t := v.(type) {
	case []any:
		return len(t), true
	case map[string]any:
		return len(t), true
	}
	return 0, false
}

func evalSchema(a *schema.Assertion, ctx *Context) Result {
	actual, err := at(ctx.Result, a.Path)
	if err != nil {
		return fail("schema", a.Path, "%v", err)
	}
	raw := []byte(a.Schema)
	source := "the inline schema"
	if a.Schema.Kind() == '"' {
		var file string
		if err = json.Unmarshal(a.Schema, &file); err != nil {
			return fail("schema", a.Path, "%v", err)
		}
		source = file
		raw, err = os.ReadFile(filepath.Join(ctx.Dir, filepath.FromSlash(file))) // #nosec G304 -- a schema file the suite names
		if err != nil {
			return fail("schema", a.Path, "read %s: %v", file, err)
		}
	}
	var s jsonschema.Schema
	if err = json.Unmarshal(raw, &s); err != nil {
		return fail("schema", a.Path, "%s is not a JSON Schema: %v", source, err)
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		return fail("schema", a.Path, "%s: %v", source, err)
	}
	if err := rs.Validate(actual); err != nil {
		r := fail("schema", a.Path, "the value does not match %s", source)
		r.Actual, r.Diff = actual, err.Error()+"\n"
		return r
	}
	return pass("schema", a.Path)
}

func evalRange(a *schema.Assertion, ctx *Context) Result {
	path := a.Path
	if path == "" {
		path = "$.range"
	}
	want, err := ctx.Docs.Range(ctx.Doc, *a.Range)
	if err != nil {
		return fail("range", path, "%v", err)
	}
	v, err := at(ctx.Result, path)
	if err != nil {
		return fail("range", path, "%v", err)
	}
	got, ok := asRange(v)
	if !ok {
		return fail("range", path, "%s is not a range", compact(v))
	}
	if got != want {
		r := fail("range", path, "expected %s, got %s%s", want, got, markerHint(a.Range, want, ctx))
		r.Expected, r.Actual = want, got
		return r
	}
	return pass("range", path)
}

// markerHint names the likely mistake behind a range that a marker made
// empty: a position marker compared as a range. A code action at the
// cursor wants an empty range, so it stays allowed everywhere a range
// operand is taken; only a mismatch says so.
func markerHint(r *schema.RangeRef, want document.Range, ctx *Context) string {
	if r == nil || r.Marker == "" || want.Start != want.End {
		return ""
	}
	pm, ok := ctx.Docs.(PositionMarker)
	if !ok || !pm.IsPosition(ctx.Doc, r.Marker) {
		return ""
	}
	return fmt.Sprintf(" (%q is a position marker, so the range is empty; write a range marker for the span)", r.Marker)
}

// asRange reads an LSP Range from decoded JSON.
func asRange(v any) (document.Range, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return document.Range{}, false
	}
	s, ok1 := asPosition(m["start"])
	e, ok2 := asPosition(m["end"])
	return document.Range{Start: s, End: e}, ok1 && ok2
}

func asPosition(v any) (document.Position, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return document.Position{}, false
	}
	l, ok1 := m["line"].(float64)
	c, ok2 := m["character"].(float64)
	if !ok1 || !ok2 || l < 0 || c < 0 {
		return document.Position{}, false
	}
	return document.Position{Line: uint32(l), Character: uint32(c)}, true
}

func evalLatency(limit string, ctx *Context) Result {
	limitD, err := time.ParseDuration(limit)
	if err != nil {
		return fail("latency", "", "%v", err)
	}
	r := Result{Matcher: "latency", Expected: limit, Actual: ctx.Duration.String()}
	if ctx.Duration > limitD {
		r.Message = fmt.Sprintf("took %s, more than %s", ctx.Duration.Round(time.Millisecond), limitD)
		return r
	}
	r.Passed = true
	return r
}

func evalNoViolations(ctx *Context) Result {
	if len(ctx.Violations) == 0 {
		return pass("no_violations", "")
	}
	lines := make([]string, len(ctx.Violations))
	for i, v := range ctx.Violations {
		lines[i] = fmt.Sprintf("%s %s %s: %s", v.Severity, v.Rule, v.Method, v.Message)
	}
	r := fail("no_violations", "", "%d conformance violation(s)", len(ctx.Violations))
	r.Diff = strings.Join(lines, "\n") + "\n"
	return r
}
