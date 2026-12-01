package diff

import (
	"testing"

	"github.com/phillarmonic/lspdev/internal/snapshot"
)

func snap(caps map[string]any, regs ...snapshot.Registration) *snapshot.Snapshot {
	return &snapshot.Snapshot{Spec: "3.17", Client: "vscode", PositionEncoding: "utf-16", Capabilities: caps, Registrations: regs, Server: &snapshot.Server{Name: "lab", Version: "1"}}
}

func TestCompareClassifies(t *testing.T) {
	base := snap(map[string]any{
		"hoverProvider":          true,
		"renameProvider":         true,
		"completionProvider":     map[string]any{"triggerCharacters": []any{".", ":"}},
		"semanticTokensProvider": map[string]any{"legend": map[string]any{"tokenTypes": []any{"variable", "keyword"}}},
		"definitionProvider":     false,
	}, snapshot.Registration{Method: "workspace/didChangeWatchedFiles"})
	head := snap(map[string]any{
		"renameProvider":         map[string]any{"prepareProvider": true},
		"completionProvider":     map[string]any{"triggerCharacters": []any{".", "@"}},
		"semanticTokensProvider": map[string]any{"legend": map[string]any{"tokenTypes": []any{"keyword", "variable"}}},
		"referencesProvider":     true,
	})
	head.Server.Version = "2"
	r := Compare(base, head, Options{})
	want := map[string]Item{
		"/capabilities/completionProvider/triggerCharacters/removal":    {Severity: Breaking},
		"/capabilities/completionProvider/triggerCharacters/addition":   {Severity: Additive},
		"/capabilities/definitionProvider/removal":                      {Severity: Metadata},
		"/capabilities/hoverProvider/removal":                           {Severity: Breaking},
		"/capabilities/referencesProvider/addition":                     {Severity: Additive},
		"/capabilities/renameProvider/prepareProvider/addition":         {Severity: Additive},
		"/capabilities/semanticTokensProvider/legend/tokenTypes/change": {Severity: Breaking},
		"/registrations/workspace~1didChangeWatchedFiles/removal":       {Severity: Breaking},
	}
	if r.Verdict != Changed || len(r.Items) != len(want) {
		t.Fatalf("%s: %+v", r.Verdict, r.Items)
	}
	for _, it := range r.Items {
		w, ok := want[it.Path+"/"+string(it.Category)]
		if !ok || w.Severity != it.Severity {
			t.Errorf("unexpected %s %s %s", it.Path, it.Category, it.Severity)
		}
	}
	if Compare(base, base, Options{}).Verdict != Equal {
		t.Error("a snapshot differs from itself")
	}
	if r := Compare(base, head, Options{ServerVersion: true}); len(r.Items) != len(want)+1 {
		t.Errorf("server version not compared: %+v", r.Items)
	}
}

func TestIncompleteIsIndeterminate(t *testing.T) {
	a := snap(map[string]any{})
	b := snap(map[string]any{})
	b.Incomplete, b.IncompleteReasons = true, []string{snapshot.ReasonUnsettled}
	if r := Compare(a, b, Options{}); r.Verdict != Indeterminate {
		t.Fatalf("%+v", r)
	}
}

func TestPolicy(t *testing.T) {
	r := Result{Verdict: Changed, Items: []Item{
		{Path: "/server/name", Severity: Metadata},
		{Path: "/capabilities/referencesProvider", Severity: Additive},
		{Path: "/capabilities/hoverProvider", Severity: Breaking},
	}}
	if o := (Policy{}).Apply(r); len(o.Failing) != 2 {
		t.Errorf("default fails additive and up: %+v", o.Failing)
	}
	if o := (Policy{FailOn: Breaking}).Apply(r); len(o.Failing) != 1 {
		t.Errorf("breaking: %+v", o.Failing)
	}
	o := (Policy{FailOn: Metadata, Ignore: []string{"/capabilities"}}).Apply(r)
	if len(o.Failing) != 1 || len(o.Ignored) != 2 || o.Verdict != Changed {
		t.Errorf("ignore: %+v", o)
	}
	if _, err := ParseSeverity("major"); err == nil {
		t.Error("unknown severity accepted")
	}
}
