package jsonpath_test

import (
	json "encoding/json/v2"
	"testing"

	"github.com/phillarmonic/lspdev/internal/jsonpath"
)

func decode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func encode(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const doc = `{"items":[{"label":"x","data":1},{"label":"y","data":2}],"odd key":{"a.b":true},"n":null}`

func TestSelect(t *testing.T) {
	v := decode(t, doc)
	for path, want := range map[string]string{
		"":                    doc,
		"$.items[1].label":    `["y"]`,
		"$.items[*].label":    `["x","y"]`,
		"$.items.*.data":      `[1,2]`,
		"$['odd key']":        `[{"a.b":true}]`,
		`$["odd key"]['a.b']`: `[true]`,
		"$.n":                 `[null]`,
		"$.missing":           `[]`,
		"$.items[9]":          `[]`,
		"$.*":                 `[[{"data":1,"label":"x"},{"data":2,"label":"y"}],null,{"a.b":true}]`,
	} {
		p, err := jsonpath.Parse(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		got := p.Select(v)
		if path == "" {
			if encode(t, got[0]) != encode(t, v) {
				t.Errorf("$: %s", encode(t, got))
			}
			continue
		}
		if g := encode(t, got); g != want {
			t.Errorf("%s: got %s, want %s", path, g, want)
		}
	}
}

func TestRemove(t *testing.T) {
	v := decode(t, doc)
	for path, want := range map[string]string{
		"$.items[*].data": `{"items":[{"label":"x"},{"label":"y"}],"n":null,"odd key":{"a.b":true}}`,
		"$.items[0]":      `{"items":[{"data":2,"label":"y"}],"n":null,"odd key":{"a.b":true}}`,
		"$.n":             `{"items":[{"data":1,"label":"x"},{"data":2,"label":"y"}],"odd key":{"a.b":true}}`,
		"$":               doc,
	} {
		p, err := jsonpath.Parse(path)
		if err != nil {
			t.Fatal(err)
		}
		if g := encode(t, p.Remove(v)); g != encode(t, decode(t, want)) {
			t.Errorf("%s: got %s", path, g)
		}
	}
	// The input is never changed.
	if encode(t, v) != encode(t, decode(t, doc)) {
		t.Error("Remove changed its input")
	}
}

func TestParseErrors(t *testing.T) {
	for _, bad := range []string{"items", "$.", "$..a", "$[", "$[x]", "$[-1]", "$['a", "$a"} {
		if _, err := jsonpath.Parse(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	if p, _ := jsonpath.Parse("$.a[*]"); !p.Wild() {
		t.Error("[*] is wild")
	}
}
