package client_test

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/client"
)

func TestRequestStreamedJoinsPartialResults(t *testing.T) {
	c := start(t, client.Config{})
	ctx := timeout(t)
	if _, err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.DidOpen(ctx, labURI, "lab", "let x = 1\nlet y = x + x\n"); err != nil {
		t.Fatal(err)
	}
	params := func() map[string]any {
		return map[string]any{
			"textDocument": map[string]any{"uri": labURI},
			"position":     map[string]any{"line": 0, "character": 4},
			"context":      map[string]any{"includeDeclaration": true},
		}
	}
	plain, err := c.RequestStreamed(ctx, "textDocument/references", params(), client.StreamOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.RequestStreamed(ctx, "textDocument/references", params(), client.StreamOptions{Partial: true, WorkDone: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.Partials != 2 || plain.Partials != 0 {
		t.Fatalf("partials = %d streamed, %d plain", got.Partials, plain.Partials)
	}
	if !equalJSON(t, got.Result, plain.Result) {
		t.Fatalf("streamed %s, plain %s", got.Result, plain.Result)
	}
	if !strings.HasPrefix(got.WorkDoneToken, "lspdev/work/") {
		t.Fatalf("work done token %q", got.WorkDoneToken)
	}
}

func equalJSON(t *testing.T, a, b jsontext.Value) bool {
	t.Helper()
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		t.Fatalf("not JSON: %s %s", a, b)
	}
	ja, _ := json.Marshal(x, json.Deterministic(true))
	jb, _ := json.Marshal(y, json.Deterministic(true))
	return string(ja) == string(jb)
}
