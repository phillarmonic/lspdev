package schema

import "encoding/json/jsontext"

// Assertion is exactly one check on a step's result. The path matchers
// (equals, subset, contains, matches, exists, count, golden, schema, and
// range) look at the value at Path. The LSP-aware ones understand the
// result's type and ignore Path. A path that does not exist at run time
// fails the assertion; it never passes it.
type Assertion struct {
	Exists       *bool              `json:"exists,omitzero"`
	Count        *int               `json:"count,omitzero"`
	NoViolations *bool              `json:"no_violations,omitzero"`
	Range        *RangeRef          `json:"range,omitzero"`
	Text         *TextAssert        `json:"text,omitzero"`
	Diagnostics  *DiagnosticsAssert `json:"diagnostics,omitzero"`
	Labels       *LabelsAssert      `json:"labels,omitzero"`
	Files        map[string]string  `json:"files,omitzero"`
	// After is a directory, relative to the suite, holding every file the
	// workspace should have after the step.
	After    string         `json:"after,omitzero"`
	Path     string         `json:"path,omitzero"`
	Matches  string         `json:"matches,omitzero"`
	Golden   string         `json:"golden,omitzero"`
	Latency  string         `json:"latency,omitzero"`
	Equals   jsontext.Value `json:"equals,omitzero"`
	Subset   jsontext.Value `json:"subset,omitzero"`
	Contains jsontext.Value `json:"contains,omitzero"`
	// Schema is a JSON Schema, inline as an object or as a file path.
	Schema    jsontext.Value   `json:"schema,omitzero"`
	Locations []LocationExpect `json:"locations,omitzero"`
	Symbols   []SymbolExpect   `json:"symbols,omitzero"`
	// Ignore lists JSON paths removed from both sides before equals or
	// golden compares, for fields that change from run to run.
	Ignore []string `json:"ignore,omitzero"`
}

// MatcherNames lists the assertion keys of which exactly one is set.
var MatcherNames = []string{
	"equals", "subset", "contains", "matches", "exists", "count", "golden", "schema", "range",
	"latency", "no_violations", "text", "diagnostics", "locations", "labels", "symbols", "files", "after",
}

// Matcher returns the name of the assertion's matcher, or "" unless
// exactly one is set.
func (a *Assertion) Matcher() string {
	if ms := a.matchers(); len(ms) == 1 {
		return ms[0]
	}
	return ""
}

func (a *Assertion) matchers() []string {
	set := []bool{
		a.Equals != nil, a.Subset != nil, a.Contains != nil, a.Matches != "", a.Exists != nil, a.Count != nil,
		a.Golden != "", a.Schema != nil, a.Range != nil, a.Latency != "", a.NoViolations != nil, a.Text != nil,
		a.Diagnostics != nil, a.Locations != nil, a.Labels != nil, a.Symbols != nil, a.Files != nil, a.After != "",
	}
	var names []string
	for i, ok := range set {
		if ok {
			names = append(names, MatcherNames[i])
		}
	}
	return names
}

// ReadsPath reports whether the named matcher reads Path.
func ReadsPath(matcher string) bool {
	switch matcher {
	case "equals", "subset", "contains", "matches", "exists", "count", "golden", "schema", "range":
		return true
	}
	return false
}

// TextAssert checks the plain text of a result: hover contents, the
// active signature's label and documentation, or a string. Line endings
// and trailing spaces are normalized; Markdown is kept as written.
// Exactly one field is set.
type TextAssert struct {
	Equals   *string `json:"equals,omitzero"`
	Contains string  `json:"contains,omitzero"`
	Matches  string  `json:"matches,omitzero"`
	// Golden is a file holding the expected text.
	Golden string `json:"golden,omitzero"`
}

// DiagnosticsAssert checks the diagnostics a step read. Every item must
// match a distinct diagnostic; with Exact, no other diagnostic may exist.
// Exact with no items asserts there are none.
type DiagnosticsAssert struct {
	Items []DiagnosticExpect `json:"items,omitzero"`
	Exact bool               `json:"exact,omitzero"`
}

// DiagnosticExpect matches a diagnostic on every field that is set.
// Message is a substring, MessageMatches a regular expression, and Code
// is compared as text. Every listed tag must be present, and every
// Related entry must match a distinct related information.
type DiagnosticExpect struct {
	Range          *RangeRef       `json:"range,omitzero"`
	At             *PositionRef    `json:"at,omitzero"`
	Severity       string          `json:"severity,omitzero"`
	Code           string          `json:"code,omitzero"`
	Message        string          `json:"message,omitzero"`
	MessageMatches string          `json:"message_matches,omitzero"`
	Source         string          `json:"source,omitzero"`
	Tags           []string        `json:"tags,omitzero"`
	Related        []RelatedExpect `json:"related,omitzero"`
}

// RelatedExpect matches a DiagnosticRelatedInformation.
type RelatedExpect struct {
	Range   *RangeRef `json:"range,omitzero"`
	Doc     string    `json:"doc"`
	Message string    `json:"message,omitzero"`
}

// LocationExpect is one location a navigation result must contain.
type LocationExpect struct {
	Doc   string   `json:"doc"`
	Range RangeRef `json:"range"`
}

// LabelsAssert checks the labels of completion items, symbols, code
// actions, or code lenses: every Include label present, no Exclude label
// present, the Order labels in that relative order, and each label in
// Kinds of that kind.
type LabelsAssert struct {
	Kinds   map[string]string `json:"kinds,omitzero"`
	Include []string          `json:"include,omitzero"`
	Exclude []string          `json:"exclude,omitzero"`
	Order   []string          `json:"order,omitzero"`
}

// SymbolExpect matches a document symbol on every field that is set, and
// its Children against the symbol's children, as a subset.
type SymbolExpect struct {
	Range    *RangeRef      `json:"range,omitzero"`
	Name     string         `json:"name"`
	Kind     string         `json:"kind,omitzero"`
	Detail   string         `json:"detail,omitzero"`
	Children []SymbolExpect `json:"children,omitzero"`
}
