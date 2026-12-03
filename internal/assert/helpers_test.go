package assert_test

import (
	json "encoding/json/v2"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/assert"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/fixture"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// docs serves fixtures, in UTF-8 to prove the encoding is honoured.
type docs struct {
	fx    map[string]*fixture.Fixture
	texts map[string]string
}

const enc = document.UTF8

func newDocs(t *testing.T, files map[string]string) docs {
	t.Helper()
	d := docs{fx: map[string]*fixture.Fixture{}, texts: map[string]string{}}
	for name, src := range files {
		f, err := fixture.Parse(src, fixture.Options{File: name})
		if err != nil {
			t.Fatal(err)
		}
		d.fx[name], d.texts[name] = f, f.Text()
	}
	return d
}

func (d docs) URI(doc string) string { return "file:///ws/" + doc }

func (d docs) Position(doc string, ref schema.PositionRef) (document.Position, error) {
	f, ok := d.fx[doc]
	if !ok {
		return document.Position{}, fmt.Errorf("no document %s", doc)
	}
	return ref.Resolve(f, enc)
}

func (d docs) Range(doc string, ref schema.RangeRef) (document.Range, error) {
	f, ok := d.fx[doc]
	if !ok {
		return document.Range{}, fmt.Errorf("no document %s", doc)
	}
	return ref.Resolve(f, enc)
}

func (d docs) Files() (map[string]string, error) { return maps.Clone(d.texts), nil }

// IsPosition reports a {|name} position marker, so a failed range
// assertion can name that mistake.
func (d docs) IsPosition(doc, name string) bool {
	f, ok := d.fx[doc]
	return ok && f.IsPosition(name)
}

func (d docs) Text(doc string) (string, error) {
	t, ok := d.texts[doc]
	if !ok {
		return "", fmt.Errorf("no document %s", doc)
	}
	return t, nil
}

// labDoc puts a two-byte é before x, so UTF-8 and UTF-16 columns differ.
const labDoc = "let {[def}{|x_def}x{def]} = 1 # é\nlet é_y = {|x_use}x + {[undef}z{undef]}\n"

func ctx(t *testing.T, result string) *assert.Context {
	t.Helper()
	var v any
	if result != "" {
		if err := json.Unmarshal([]byte(result), &v); err != nil {
			t.Fatal(err)
		}
	}
	return &assert.Context{Result: v, Docs: newDocs(t, map[string]string{"main.lab": labDoc}), Doc: "main.lab", Dir: t.TempDir()}
}

// assertion decodes one assertion the way a suite would carry it.
func assertion(t *testing.T, src string) *schema.Assertion {
	t.Helper()
	var a schema.Assertion
	if err := json.Unmarshal([]byte(src), &a); err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	return &a
}

// expectPass and expectFail run an assertion and check the outcome; a
// failure must explain itself with every wanted fragment in its report.
func expectPass(t *testing.T, a string, c *assert.Context) assert.Result {
	t.Helper()
	r := assert.Eval(assertion(t, a), c)
	if !r.Passed {
		t.Errorf("%s: failed:\n%s", a, r)
	}
	return r
}

func expectFail(t *testing.T, a string, c *assert.Context, want ...string) assert.Result {
	t.Helper()
	r := assert.Eval(assertion(t, a), c)
	if r.Passed {
		t.Errorf("%s: passed, want a failure", a)
		return r
	}
	report := r.String()
	for _, w := range want {
		if !strings.Contains(report, w) {
			t.Errorf("%s: report lacks %q:\n%s", a, w, report)
		}
	}
	return r
}

// position of a marker in UTF-8, for building results.
func rangeJSON(t *testing.T, marker string) string {
	t.Helper()
	r, err := newDocs(t, map[string]string{"main.lab": labDoc}).Range("main.lab", schema.RangeRef{Marker: marker})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(r)
	return string(b)
}
