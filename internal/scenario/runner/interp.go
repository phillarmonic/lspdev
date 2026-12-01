package runner

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"maps"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// values are the names ${...} can reference: variables, secrets as
// secrets.NAME, the built-ins, and a case's captures.
type values map[string]string

func (v values) with(extra map[string]string) values {
	out := make(values, len(v)+len(extra))
	maps.Copy(out, v)
	maps.Copy(out, extra)
	return out
}

// expand replaces each ${name} with its value. "$${" is a literal "${".
// The suite was validated, so an unknown name cannot occur; one is left
// as written.
func (v values) expand(s string) string {
	if !strings.Contains(s, "${") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "$${"):
			b.WriteString("${")
			i += 3
		case strings.HasPrefix(s[i:], "${"):
			end := strings.IndexByte(s[i+2:], '}')
			if end < 0 {
				b.WriteString(s[i:])
				return b.String()
			}
			ref := s[i : i+3+end]
			if val, ok := v[s[i+2:i+2+end]]; ok {
				b.WriteString(val)
			} else {
				b.WriteString(ref)
			}
			i += len(ref)
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

// expandJSON expands references inside the string values of a JSON
// document. Keys and non-string values are left alone, so a value can
// never break the document's structure.
func (v values) expandJSON(raw jsontext.Value) (jsontext.Value, error) {
	if len(raw) == 0 || !strings.Contains(string(raw), "${") {
		return raw, nil
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	b, err := json.Marshal(v.walk(doc), json.Deterministic(true))
	return b, err
}

func (v values) walk(x any) any {
	switch t := x.(type) {
	case string:
		return v.expand(t)
	case []any:
		for i := range t {
			t[i] = v.walk(t[i])
		}
	case map[string]any:
		for k := range t {
			t[k] = v.walk(t[k])
		}
	}
	return x
}

// assertion returns a copy of a with references in its expected values
// expanded.
func (v values) assertion(a *schema.Assertion) (*schema.Assertion, error) {
	out := *a
	var err error
	for _, f := range []*jsontext.Value{&out.Equals, &out.Subset, &out.Contains} {
		if *f, err = v.expandJSON(*f); err != nil {
			return nil, err
		}
	}
	out.Matches = v.expand(a.Matches)
	if a.Text != nil {
		t := *a.Text
		if t.Equals != nil {
			e := v.expand(*t.Equals)
			t.Equals = &e
		}
		t.Contains = v.expand(t.Contains)
		out.Text = &t
	}
	return &out, nil
}

// redactor hides secret values in anything a report prints.
type redactor []string

func newRedactor(secrets []string) redactor {
	var r redactor
	for _, s := range secrets {
		if s != "" {
			r = append(r, s)
		}
	}
	// Longest first, so a secret that contains another is hidden whole.
	slices.SortFunc(r, func(a, b string) int { return len(b) - len(a) })
	return r
}

const hidden = "[secret]"

func (r redactor) string(s string) string {
	for _, secret := range r {
		s = strings.ReplaceAll(s, secret, hidden)
	}
	return s
}

// value hides secrets in a decoded JSON value.
func (r redactor) value(v any) any {
	if len(r) == 0 || v == nil {
		return v
	}
	b, err := json.Marshal(v)
	if err != nil || r.string(string(b)) == string(b) {
		return v
	}
	var out any
	if json.Unmarshal([]byte(r.string(string(b))), &out) != nil {
		return hidden
	}
	return out
}
