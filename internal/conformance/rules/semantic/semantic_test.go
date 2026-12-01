package semantic_test

import (
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/conformance/conftest"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/semantic"
)

const (
	emojiURI  = "file:///lab/emoji.lab"
	emojiText = "# 𝄞 note\nlet x = 1\nx\n"
)

var (
	td      = map[string]any{"uri": conftest.LabURI}
	at10    = map[string]any{"textDocument": td, "position": map[string]any{"line": 1, "character": 0}}
	justDoc = map[string]any{"textDocument": td}
)

// step is one thing a test session does after opening the lab document.
type step func(r *conftest.Run)

func call(method string, params any) step {
	return func(r *conftest.Run) { _, _ = r.Call(0, method, params) }
}

func closeLab(r *conftest.Run) {
	r.Notify("textDocument/didClose", map[string]any{"textDocument": td})
}

func emoji(r *conftest.Run) {
	r.Open(emojiURI, emojiText)
	_, _ = r.Call(0, "textDocument/definition", map[string]any{
		"textDocument": map[string]any{"uri": emojiURI}, "position": map[string]any{"line": 2, "character": 0},
	})
}

func session(t *testing.T, version string, steps []step, faults ...string) *engine.Report {
	t.Helper()
	r := conftest.Start(t, version, faults...)
	r.Initialize()
	r.OpenLab()
	for _, s := range steps {
		s(r)
	}
	r.Shutdown(true)
	return r.Report()
}

// every exercises each request the semantic rules judge, on documents
// with and without a surrogate pair, then closes one.
var every = []step{
	call("textDocument/hover", at10),
	call("textDocument/completion", at10),
	call("textDocument/definition", at10),
	call("textDocument/documentSymbol", justDoc),
	call("textDocument/semanticTokens/full", justDoc),
	call("textDocument/foldingRange", justDoc),
	call("textDocument/codeAction", map[string]any{
		"textDocument": td,
		"range":        map[string]any{"start": map[string]any{"line": 1, "character": 0}, "end": map[string]any{"line": 1, "character": 1}},
		"context":      map[string]any{"diagnostics": []any{}},
	}),
	call("textDocument/rename", map[string]any{"textDocument": td, "position": map[string]any{"line": 0, "character": 4}, "newName": "y"}),
	emoji,
	closeLab,
}

func TestCleanLabHasNoSemanticViolation(t *testing.T) {
	for _, v := range engine.Versions {
		t.Run(v+"/full", func(t *testing.T) {
			conftest.ExpectNone(t, conftest.Start(t, v).Full())
		})
		t.Run(v+"/every", func(t *testing.T) {
			conftest.ExpectNone(t, session(t, v, every))
		})
	}
}

func TestFaults(t *testing.T) {
	labPtr := "file:~1~1~1lab~1main.lab"
	tests := []struct {
		fault, rule, path, needle string
		steps                     []step
	}{
		{"semantic.diagnostic-out-of-bounds", "LSP-SEM-001", "/params/diagnostics/0/range", "start line-out-of-range", nil},
		{"semantic.position-inside-surrogate", "LSP-SEM-001", "/result/range", "start inside-code-point", []step{emoji}},
		{"semantic.diagnostics-after-close", "LSP-SEM-002", "/params/diagnostics", "which the client closed", []step{closeLab}},
		{"semantic.future-diagnostic-version", "LSP-SEM-003", "/params/version", "version 2, a version the client never sent", nil},
		{"semantic.overlapping-quickfix", "LSP-SEM-004", "/result/0/edit/changes/" + labPtr + "/1", "overlaps edit 0", []step{every[6]}},
		{"semantic.stale-edit-version", "LSP-SEM-005", "/result/documentChanges/0/textDocument/version", "version 0 but the client has version 1", []step{every[7]}},
		{"semantic.completion-edit-elsewhere", "LSP-SEM-006", "/result/items/0/textEdit/range", "does not contain the request position 1:0", []step{every[1]}},
		{"semantic.selection-outside-range", "LSP-SEM-007", "/result/0/selectionRange", "is not inside range", []step{every[3]}},
		{"semantic.hover-range-elsewhere", "LSP-SEM-008", "/result/range", "does not contain the hovered position 1:0", []step{every[0]}},
		{"semantic.token-data-truncated", "LSP-SEM-009", "/result/data", "4 integers", []step{every[4]}},
		{"semantic.folding-past-end", "LSP-SEM-010", "/result/0/endLine", "endLine 9 is past", []step{every[5]}},
	}
	for _, tt := range tests {
		for _, v := range engine.Versions {
			t.Run(tt.fault+"/"+v, func(t *testing.T) {
				got := conftest.ExpectOne(t, session(t, v, tt.steps, tt.fault), tt.rule)
				if got.Path != tt.path || !strings.Contains(got.Message, tt.needle) || got.From != engine.Server {
					t.Fatalf("violation = %+v", got)
				}
			})
		}
	}
}
