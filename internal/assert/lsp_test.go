package assert_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/assert"
)

func TestTextFromHoverShapes(t *testing.T) {
	for result, want := range map[string]string{
		`{"contents":{"kind":"markdown","value":"let x = 1  \r\n\n\n\ndefined here\n"}}`: "let x = 1\n\ndefined here",
		`{"contents":"plain"}`: "plain",
		`{"contents":[{"language":"lab","value":"let x = 1"},"doc"]}`:                                     "```lab\nlet x = 1\n```\n\ndoc",
		`{"signatures":[{"label":"f(a)"},{"label":"g(b)","documentation":"second"}],"activeSignature":1}`: "g(b)\n\nsecond",
	} {
		c := ctx(t, result)
		got, err := assert.Text(c.Result)
		if err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", result, got, err, want)
		}
	}
	if _, err := assert.Text(nil); err == nil {
		t.Error("a null hover has no text")
	}
}

func TestText(t *testing.T) {
	c := ctx(t, `{"contents":{"kind":"markdown","value":"let x = 1\n\nA number."}}`)
	expectPass(t, `{"text":{"equals":"let x = 1\n\nA number.\n"}}`, c)
	expectPass(t, `{"text":{"contains":"A number"}}`, c)
	expectPass(t, `{"text":{"matches":"^let \\w+ ="}}`, c)
	expectFail(t, `{"text":{"equals":"let x = 2\n\nA number."}}`, c, "the text differs", "-let x = 2", "+let x = 1")
	expectFail(t, `{"text":{"contains":"string"}}`, c, `does not contain "string"`, "A number.")
	expectFail(t, `{"text":{"matches":"^const"}}`, c, "does not match /^const/")
	expectFail(t, `{"text":{"contains":"x"}}`, ctx(t, `null`), "the result is null")
}

func TestTextGolden(t *testing.T) {
	c := ctx(t, `{"contents":"let x = 1"}`)
	expectFail(t, `{"text":{"golden":"hover.md"}}`, c, "golden file hover.md does not exist; run with --update")
	c.Update = true
	if r := expectPass(t, `{"text":{"golden":"hover.md"}}`, c); !r.Updated || r.Message != "created hover.md" {
		t.Errorf("update: %+v", r)
	}
	c.Update = false
	expectPass(t, `{"text":{"golden":"hover.md"}}`, c)
	c.Result = map[string]any{"contents": "let x = 2"}
	expectFail(t, `{"text":{"golden":"hover.md"}}`, c, "the text differs from golden file hover.md", "-let x = 1", "+let x = 2")
}

const diags = `[
 {"range":{"start":{"line":1,"character":15},"end":{"line":1,"character":16}},"severity":1,"code":"undefined","source":"lab","message":"z is not defined","tags":[1],
  "relatedInformation":[{"location":{"uri":"file:///ws/main.lab","range":{"start":{"line":0,"character":4},"end":{"line":0,"character":5}}},"message":"x is defined here"}]},
 {"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":3}},"severity":2,"code":7,"message":"style"}
]`

func TestDiagnostics(t *testing.T) {
	c := ctx(t, diags)
	expectPass(t, `{"diagnostics":{"items":[{"range":"undef","severity":"error","code":"undefined","source":"lab","message":"z is"}]}}`, c)
	expectPass(t, `{"diagnostics":{"items":[{"at":"undef","tags":["unnecessary"],"message_matches":"^z ","related":[{"doc":"main.lab","range":"def","message":"defined"}]}]}}`, c)
	expectPass(t, `{"diagnostics":{"items":[{"severity":"warning","code":"7"},{"severity":"error"}],"exact":true}}`, c)
	expectPass(t, `{"diagnostics":{"exact":true}}`, ctx(t, `{"kind":"full","items":[]}`))
	expectPass(t, `{"diagnostics":{"items":[{"severity":"error"}]}}`, ctx(t, `{"uri":"file:///ws/main.lab","diagnostics":`+diags+`}`))

	expectFail(t, `{"diagnostics":{"items":[{"range":"def","severity":"error"}]}}`, c,
		"1 expected not found", "expected, not found:", "- 0:4-0:5, severity error",
		"the server reported 2:", "- 1:15-1:16 error undefined: z is not defined (lab) [unnecessary]", "- 0:0-0:3 warning 7: style")
	expectFail(t, `{"diagnostics":{"items":[{"severity":"error"}],"exact":true}}`, c, "1 unexpected", "unexpected:", "- 0:0-0:3 warning 7: style")
	expectFail(t, `{"diagnostics":{"items":[{"tags":["deprecated"]}]}}`, c, "tags deprecated")
	expectFail(t, `{"diagnostics":{"items":[{"related":[{"doc":"main.lab","range":"undef"}]}]}}`, c, "1 related")
	// One actual diagnostic cannot satisfy two expectations.
	expectFail(t, `{"diagnostics":{"items":[{"severity":"error"},{"code":"undefined"}]}}`, c, "1 expected not found")
	expectFail(t, `{"diagnostics":{"exact":true}}`, ctx(t, `{"kind":"unchanged","resultId":"1"}`), "the pull report is unchanged")
}

func TestLocations(t *testing.T) {
	def := rangeJSON(t, "def")
	use := rangeJSON(t, "undef")
	c := ctx(t, `[{"uri":"file:///ws/main.lab","range":`+def+`},{"uri":"file:///ws/main.lab","range":`+use+`}]`)
	expectPass(t, `{"locations":[{"doc":"main.lab","range":"undef"},{"doc":"main.lab","range":"def"}]}`, c)
	expectPass(t, `{"locations":[{"doc":"main.lab","range":"def"}]}`, ctx(t, `{"uri":"file:///ws/main.lab","range":`+def+`}`))
	expectPass(t, `{"locations":[{"doc":"main.lab","range":"def"}]}`,
		ctx(t, `[{"targetUri":"file:///ws/main.lab","targetRange":{"start":{"line":0,"character":0},"end":{"line":0,"character":9}},"targetSelectionRange":`+def+`}]`))
	expectFail(t, `{"locations":[{"doc":"main.lab","range":"x_use"}]}`, c,
		"1 expected location(s) not found", "- main.lab 1:11-1:11", "the server returned 2:", "- file:///ws/main.lab 0:4-0:5")
	expectFail(t, `{"locations":[{"doc":"main.lab","range":"def"}]}`, ctx(t, `null`), "the server returned no locations")
	expectFail(t, `{"locations":[{"doc":"main.lab","range":"def"}]}`, ctx(t, `"x"`), "a string is not a location")
}

func TestLabels(t *testing.T) {
	c := ctx(t, `{"isIncomplete":false,"items":[{"label":"y","kind":6,"sortText":"b"},{"label":"x","kind":6,"sortText":"a"},{"label":"let","kind":14}]}`)
	expectPass(t, `{"labels":{"include":["x","y"],"exclude":["z"],"order":["x","y","let"],"kinds":{"x":"variable","let":"keyword"}}}`, c)
	expectFail(t, `{"labels":{"include":["z"],"exclude":["let"]}}`, c, `"z" is missing; "let" is present`, "the result has 3:", "- x\n")
	expectFail(t, `{"labels":{"order":["y","x"]}}`, c, `"x" comes before "y"`)
	expectFail(t, `{"labels":{"kinds":{"x":"function"}}}`, c, `"x" is variable, not function`)
	symbols := ctx(t, `[{"name":"Lab","kind":5,"children":[{"name":"x","kind":13}]}]`)
	expectPass(t, `{"labels":{"include":["Lab","x"],"kinds":{"Lab":"class"}}}`, symbols)
	expectFail(t, `{"labels":{"kinds":{"x":"constant"}}}`, symbols, `"x" is variable, not constant`)
	expectPass(t, `{"labels":{"include":["Define all"]}}`, ctx(t, `[{"title":"Define all","kind":"source"},{"command":{"title":"Run"}}]`))
}

func TestSymbols(t *testing.T) {
	def := rangeJSON(t, "def")
	c := ctx(t, `[{"name":"y","kind":13},{"name":"x","kind":13,"detail":"1","range":`+def+`,"selectionRange":`+def+`,"children":[{"name":"inner","kind":7}]}]`)
	expectPass(t, `{"symbols":[{"name":"x","kind":"variable","detail":"1","range":"def","children":[{"name":"inner","kind":"property"}]},{"name":"y"}]}`, c)
	expectPass(t, `{"symbols":[{"name":"x","range":"def"}]}`,
		ctx(t, `[{"name":"x","kind":13,"location":{"uri":"file:///ws/main.lab","range":`+def+`}}]`))
	expectFail(t, `{"symbols":[{"name":"x","children":[{"name":"inner","kind":"field"}]}]}`, c,
		"1 expected symbol(s) not found", "- x > inner (field)", "the server returned:", "  x variable 0:4-0:5", "    inner property")
	expectFail(t, `{"symbols":[{"name":"z"}]}`, c, "- z\n")
	expectFail(t, `{"symbols":[{"name":"x","range":"undef"}]}`, c, "- x (with a range)")
	expectFail(t, `{"symbols":[{"name":"x"}]}`, ctx(t, `{"name":"x"}`), "an object is not a list of symbols")
}

func TestFiles(t *testing.T) {
	c := ctx(t, "")
	text, _ := c.Docs.Text("main.lab")
	expectFail(t, `{"files":{"main.lab":"after/main.lab"}}`, c, "golden file after/main.lab does not exist; run with --update")
	c.Update = true
	expectPass(t, `{"files":{"main.lab":"after/main.lab"}}`, c)
	c.Update = false
	if b, err := os.ReadFile(filepath.Join(c.Dir, "after", "main.lab")); err != nil || string(b) != text {
		t.Fatalf("update wrote %q, %v", b, err)
	}
	expectPass(t, `{"files":{"main.lab":"after/main.lab"}}`, c)
	if err := os.WriteFile(filepath.Join(c.Dir, "after", "main.lab"), []byte(strings.Replace(text, "= 1", "= 2", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	expectFail(t, `{"files":{"main.lab":"after/main.lab"}}`, c, "main.lab differs from golden file after/main.lab", "--- after/main.lab", "-let x = 2 # é", "+let x = 1 # é")
	expectFail(t, `{"files":{"other.lab":"after/other.lab"}}`, c, "no document other.lab")
}

func TestGolden(t *testing.T) {
	c := ctx(t, `[{"name":"x","kind":13,"detail":"1"},{"name":"é","kind":13,"detail":"2"}]`)
	const a = `{"golden":"golden/symbols.json","ignore":["$[*].detail"]}`
	expectFail(t, a, c, "golden file golden/symbols.json does not exist; run with --update to create it")
	c.Update = true
	expectPass(t, a, c)
	c.Update = false
	b, err := os.ReadFile(filepath.Join(c.Dir, "golden", "symbols.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := "[\n  {\n    \"kind\": 13,\n    \"name\": \"x\"\n  },\n  {\n    \"kind\": 13,\n    \"name\": \"é\"\n  }\n]\n"
	if string(b) != want {
		t.Errorf("golden file:\n%s\nwant:\n%s", b, want)
	}
	expectPass(t, a, c)
	c.Result.([]any)[1].(map[string]any)["detail"] = "changed, but ignored"
	expectPass(t, a, c)
	c.Result.([]any)[1].(map[string]any)["kind"] = float64(12)
	expectFail(t, a, c, "the value differs from golden file golden/symbols.json", `-    "kind": 13,`, `+    "kind": 12,`)
	expectFail(t, `{"golden":"golden/symbols.json","path":"$[0]"}`, c, "--- golden/symbols.json")
}

// TestGoldenBytesStable proves a golden file's bytes depend only on the
// value: maps built in any insertion order, re-run many times, and
// rewritten under update all give the same bytes.
func TestGoldenBytesStable(t *testing.T) {
	build := func(keys []string) any {
		m := map[string]any{}
		for i, k := range keys {
			m[k] = map[string]any{"i": float64(i), "nested": map[string]any{"b": true, "a": nil, "c": []any{"é", 1.5}}}
		}
		return m
	}
	first := assert.GoldenJSON(build([]string{"alpha", "beta", "gamma", "delta"}))
	for range 50 {
		if got := assert.GoldenJSON(build([]string{"alpha", "beta", "gamma", "delta"})); string(got) != string(first) {
			t.Fatalf("run differs:\n%s\nvs\n%s", got, first)
		}
	}
	if !strings.HasSuffix(string(first), "}\n") || strings.Contains(string(first), "\r") {
		t.Errorf("golden JSON ends with one LF: %q", first[len(first)-4:])
	}

	c := ctx(t, "")
	c.Result, c.Update = build([]string{"alpha", "beta", "gamma", "delta"}), true
	const a = `{"golden":"g.json"}`
	expectPass(t, a, c)
	path := filepath.Join(c.Dir, "g.json")
	before, _ := os.ReadFile(path)
	for range 5 {
		if r := expectPass(t, a, c); r.Updated {
			t.Error("an unchanged golden file is not rewritten")
		}
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) || string(before) != string(first) {
		t.Errorf("golden bytes moved:\n%s\nvs\n%s", before, after)
	}
}
