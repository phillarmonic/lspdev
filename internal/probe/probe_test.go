package probe_test

import (
	"encoding/json/jsontext"
	"slices"
	"testing"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/probe"
)

func positions(ss []probe.Sample) []document.Position {
	out := make([]document.Position, len(ss))
	for i, s := range ss {
		out[i] = s.Pos
	}
	return out
}

func TestSamplesCountInTheNegotiatedEncoding(t *testing.T) {
	text := document.NewText("𝄞 alpha\nbeta gamma\ndelta\n")
	got := probe.Samples(text, document.UTF16, probe.SampleOptions{Identifiers: 2})
	want := []probe.Sample{
		{Kind: "identifier", Pos: document.Position{Line: 0, Character: 3}}, // after a surrogate pair
		{Kind: "identifier", Pos: document.Position{Line: 2, Character: 0}},
		{Kind: "line-start", Pos: document.Position{}},
		{Kind: "line-start", Pos: document.Position{Line: 2}}, // already sampled as delta; kept once
		{Kind: "end-of-file", Pos: document.Position{Line: 3}},
	}
	want = slices.DeleteFunc(want, func(s probe.Sample) bool { return s.Kind == "line-start" && s.Pos.Line == 2 })
	if !slices.Equal(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	utf8 := probe.Samples(text, document.UTF8, probe.SampleOptions{Identifiers: 1})
	if utf8[0].Pos.Character != 5 {
		t.Fatalf("utf-8 sample = %+v, want character 5", utf8[0])
	}
}

func TestSamplesPutMarkersFirstAndSeedsAreStable(t *testing.T) {
	text := document.NewText("a b c d e f g h\n")
	marker := document.Position{Character: 4}
	opts := probe.SampleOptions{Markers: map[string]document.Position{"m": marker}, Identifiers: 3, Seed: 7}
	first := probe.Samples(text, document.UTF16, opts)
	if first[0] != (probe.Sample{Kind: "marker:m", Pos: marker}) {
		t.Fatalf("first sample = %+v", first[0])
	}
	if again := probe.Samples(text, document.UTF16, opts); !slices.Equal(first, again) {
		t.Fatalf("same seed, different samples: %+v vs %+v", first, again)
	}
	opts.Seed = 0
	even := positions(probe.Samples(text, document.UTF16, opts))
	if !slices.Contains(even, document.Position{Character: 0}) || !slices.Contains(even, document.Position{Character: 14}) {
		t.Fatalf("seed 0 should take the first and last identifier: %+v", even)
	}
}

func planner(t *testing.T, caps string) *probe.Planner {
	t.Helper()
	p, err := probe.NewPlanner(jsontext.Value(caps), "3.17", document.UTF16)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func methods(ps []probe.Probe) []string {
	var out []string
	for _, p := range ps {
		if !slices.Contains(out, p.Method) {
			out = append(out, p.Method)
		}
	}
	return out
}

func TestPlanFollowsTheCapabilities(t *testing.T) {
	p := planner(t, `{"textDocumentSync": 2, "hoverProvider": true, "renameProvider": {"prepareProvider": false},
		"semanticTokensProvider": {"legend": {"tokenTypes": [], "tokenModifiers": []}, "full": {"delta": true}},
		"inlineCompletionProvider": true}`)
	text := document.NewText("let x\n")
	doc := probe.Doc{URI: "file:///a", Text: text, Samples: probe.Samples(text, document.UTF16, probe.SampleOptions{})}
	got := methods(p.Document(doc))
	want := []string{"textDocument/hover", "textDocument/rename", "textDocument/semanticTokens/full"}
	if !slices.Equal(got, want) {
		t.Fatalf("methods = %v, want %v (inlineCompletion is 3.18 only, prepareRename is off)", got, want)
	}
	if !p.SyncsChanges() || !p.Advertises("textDocument/didOpen") || p.Advertises("textDocument/didSave") {
		t.Fatal("a bare TextDocumentSyncKind implies open, close, and change, and nothing else")
	}
	ws := methods(p.Workspace())
	if !slices.Equal(ws, []string{probe.DollarProbe}) {
		t.Fatalf("workspace probes = %v", ws)
	}
}

func TestFollowUps(t *testing.T) {
	p := planner(t, `{"completionProvider": {"resolveProvider": true}, "codeActionProvider": {"resolveProvider": true},
		"semanticTokensProvider": {"legend": {"tokenTypes": [], "tokenModifiers": []}, "full": {"delta": true}}}`)
	for _, tt := range []struct {
		method, result, want string
	}{
		{"textDocument/completion", `{"isIncomplete": false, "items": [{"label": "x"}]}`, "completionItem/resolve"},
		{"textDocument/completion", `[]`, ""},
		{"textDocument/semanticTokens/full", `{"resultId": "1", "data": []}`, "textDocument/semanticTokens/full/delta"},
		{"textDocument/codeAction", `[{"title": "fix", "data": 1}, {"title": "run", "command": "x"}]`, "codeAction/resolve"},
		{"textDocument/codeAction", `[{"title": "done", "edit": {}}]`, ""},
	} {
		got := methods(p.FollowUps(probe.Probe{Method: tt.method, URI: "file:///a"}, jsontext.Value(tt.result)))
		if (tt.want == "" && len(got) != 0) || (tt.want != "" && !slices.Equal(got, []string{tt.want})) {
			t.Errorf("%s %s: follow-ups %v, want %q", tt.method, tt.result, got, tt.want)
		}
	}
}

func TestCoverage(t *testing.T) {
	p := planner(t, `{"hoverProvider": true, "completionProvider": {"resolveProvider": true},
		"workspace": {"fileOperations": {"didCreate": {"filters": []}}}}`)
	got := p.Coverage(map[string]probe.Tally{"textDocument/hover": {Sent: 3, Failed: 1}})
	status := map[string]string{}
	for _, u := range got {
		status[u.Method] = u.Status
	}
	want := map[string]string{
		"textDocument/hover":       probe.Exercised,
		"textDocument/completion":  probe.NotReached,
		"completionItem/resolve":   probe.NotReached,
		"workspace/didCreateFiles": probe.Skipped,
	}
	for m, s := range want {
		if status[m] != s {
			t.Errorf("%s: %q, want %q (all: %+v)", m, status[m], s, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("coverage lists %d methods, want %d: %+v", len(got), len(want), got)
	}
}
