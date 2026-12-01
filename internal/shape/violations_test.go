package shape

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"os"
	"testing"

	"github.com/phillarmonic/lspdev/internal/metamodel"
	"github.com/phillarmonic/lspdev/internal/metamodel/data"
)

type corpusCase struct {
	Type      *metamodel.Type `json:"type"`
	Name      string          `json:"name"`
	Version   string          `json:"version"`
	Method    string          `json:"method"`
	Part      string          `json:"part"`
	Raw       string          `json:"raw"`
	Kind      Kind            `json:"kind"`
	Path      string          `json:"path"`
	Severity  Severity        `json:"severity"`
	Branch    string          `json:"branch"`
	CauseKind Kind            `json:"causeKind"`
	CausePath string          `json:"causePath"`
	Value     jsontext.Value  `json:"value"`
	Strict    bool            `json:"strict"`
}

// TestViolationCorpus runs every fixture in testdata/violations.json and
// requires exactly one violation of the expected kind at the expected JSON
// Pointer. Every violation kind must have a fixture.
func TestViolationCorpus(t *testing.T) {
	raw, err := os.ReadFile("testdata/violations.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []corpusCase
	if err = json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	models := map[string]*metamodel.Model{}
	for _, ver := range data.Versions() {
		if models[ver], err = metamodel.Load(ver); err != nil {
			t.Fatal(err)
		}
	}
	covered := map[Kind]bool{}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			v := New(models[c.Version], Options{Strict: c.Strict})
			value := c.Value
			if c.Raw != "" {
				value = jsontext.Value(c.Raw)
			}
			var vs []Violation
			switch {
			case c.Method != "" && c.Part == "params":
				vs, err = v.Params(c.Method, value)
			case c.Method != "":
				vs, err = v.Result(c.Method, value)
			default:
				vs = v.Validate(value, c.Type)
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(vs) != 1 {
				t.Fatalf("want exactly one violation, got %d: %v", len(vs), vs)
			}
			got := vs[0]
			if got.Kind != c.Kind || got.Path != c.Path {
				t.Fatalf("got %s at %q, want %s at %q (%v)", got.Kind, got.Path, c.Kind, c.Path, got)
			}
			wantSev := c.Severity
			if wantSev == "" {
				wantSev = SeverityError
			}
			if got.Severity != wantSev {
				t.Errorf("severity %s, want %s", got.Severity, wantSev)
			}
			if c.Branch != "" && got.Branch != c.Branch {
				t.Errorf("closest branch %q, want %q", got.Branch, c.Branch)
			}
			if c.CauseKind != "" && (got.Cause == nil || got.Cause.Kind != c.CauseKind || got.Cause.Path != c.CausePath) {
				t.Errorf("cause %v, want %s at %s", got.Cause, c.CauseKind, c.CausePath)
			}
			if got.Message == "" {
				t.Error("empty message")
			}
			covered[c.Kind] = true
		})
	}
	for _, k := range Kinds {
		if !covered[k] {
			t.Errorf("violation kind %s has no fixture", k)
		}
	}
}

// TestOrPrefersTheExactBranch covers typescript-language-server's
// semanticTokensProvider: documentSelector is unknown to SemanticTokensOptions,
// the first branch, but declared by SemanticTokensRegistrationOptions.
func TestOrPrefersTheExactBranch(t *testing.T) {
	m, err := metamodel.Load("3.17")
	if err != nil {
		t.Fatal(err)
	}
	vs, err := New(m, Options{}).ValidateNamed(jsontext.Value(
		`{"semanticTokensProvider":{"documentSelector":null,"legend":{"tokenTypes":[],"tokenModifiers":[]},"full":true}}`),
		"ServerCapabilities")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("want no violations, got %v", vs)
	}
	// A property no branch declares is still reported once.
	vs, err = New(m, Options{}).ValidateNamed(jsontext.Value(
		`{"semanticTokensProvider":{"bogus":1,"legend":{"tokenTypes":[],"tokenModifiers":[]}}}`),
		"ServerCapabilities")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Kind != UnknownProperty || vs[0].Path != "/semanticTokensProvider/bogus" {
		t.Fatalf("want one unknown-property at /semanticTokensProvider/bogus, got %v", vs)
	}
}

func TestPointerEscaping(t *testing.T) {
	if got := pointer("/a", "b~/c"); got != "/a/b~0~1c" {
		t.Errorf("pointer = %q", got)
	}
}
