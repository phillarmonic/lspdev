package clientprofile

import (
	"encoding/json/jsontext"
	"errors"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/shape"
)

func TestMerge(t *testing.T) {
	tests := []struct {
		name, base, want string
		patches          []string
	}{
		{name: "nested merge", base: `{"a":{"b":1,"c":2}}`, patches: []string{`{"a":{"c":3,"d":4}}`}, want: `{"a":{"b":1,"c":3,"d":4}}`},
		{name: "null removes", base: `{"a":{"b":1,"c":2}}`, patches: []string{`{"a":{"b":null}}`}, want: `{"a":{"c":2}}`},
		{name: "array replaces", base: `{"a":[1,2]}`, patches: []string{`{"a":[3]}`}, want: `{"a":[3]}`},
		{name: "in order", base: `{}`, patches: []string{`{"a":1}`, `{"a":2}`}, want: `{"a":2}`},
		{name: "object over scalar", base: `{"a":true}`, patches: []string{`{"a":{"b":true}}`}, want: `{"a":{"b":true}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			patches := make([]jsontext.Value, len(tt.patches))
			for i, p := range tt.patches {
				patches[i] = jsontext.Value(p)
			}
			got, err := Merge(jsontext.Value(tt.base), patches...)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestMergeRejectsInvalidJSON(t *testing.T) {
	if _, err := Merge(jsontext.Value(`{}`), jsontext.Value(`{"a":`)); err == nil {
		t.Fatal("no error for invalid JSON")
	}
}

func TestResolveAppliesOverrides(t *testing.T) {
	caps, err := Resolve(Cell{Profile: Neovim, Spec: "3.17"},
		jsontext.Value(`{"general":{"positionEncodings":["utf-16"]},"textDocument":{"hover":null}}`))
	if err != nil {
		t.Fatal(err)
	}
	s := string(caps)
	if !strings.Contains(s, `"positionEncodings":["utf-16"]`) {
		t.Errorf("override not applied: %s", s)
	}
	if strings.Contains(s, `"hover"`) {
		t.Errorf("hover not removed: %s", s)
	}
	if strings.Contains(s, "noActiveParameterSupport") {
		t.Errorf("3.18-only property kept for 3.17: %s", s)
	}
}

func TestResolveRejectsInvalidOverride(t *testing.T) {
	_, err := Resolve(Cell{Profile: Minimal, Spec: "3.17"},
		jsontext.Value(`{"textDocument":{"hover":{"contentFormat":"markdown"}}}`))
	invalid, ok := errors.AsType[*InvalidError](err)
	if !ok {
		t.Fatalf("err = %v, want *InvalidError", err)
	}
	if len(invalid.Violations) == 0 || invalid.Violations[0].Kind != shape.WrongType {
		t.Fatalf("violations = %v", invalid.Violations)
	}
	if !strings.Contains(err.Error(), "/textDocument/hover/contentFormat") {
		t.Fatalf("error does not name the path: %v", err)
	}
}

func TestResolveKeepsUnknownOverrides(t *testing.T) {
	caps, err := Resolve(Cell{Profile: Minimal, Spec: "3.17"}, jsontext.Value(`{"textDocument":{"proposedThing":{"x":true}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(caps), "proposedThing") {
		t.Fatalf("unknown override dropped: %s", caps)
	}
}

func TestForTrimsTo317(t *testing.T) {
	p, err := Get(VSCode)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := p.For("3.17")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(tr.Capabilities), "snippetEditSupport") {
		t.Fatal("3.18-only workspaceEdit.snippetEditSupport kept for 3.17")
	}
	want := "/workspace/workspaceEdit/snippetEditSupport"
	found := false
	for _, d := range tr.Dropped {
		found = found || d == want
	}
	if !found {
		t.Fatalf("Dropped %v does not list %s", tr.Dropped, want)
	}
}
