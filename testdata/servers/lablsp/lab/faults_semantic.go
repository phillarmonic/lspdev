package lab

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// Semantic faults: results that fit their types but not the document they
// describe.
var (
	faultDiagnosticOutOfBounds = register("semantic.diagnostic-out-of-bounds",
		"publishes an extra diagnostic on a line past the end of the document")
	faultPositionInsideSurrogate = register("semantic.position-inside-surrogate",
		"answers definition with a range that starts inside the UTF-16 surrogate pair at line 0, character 3")
	faultDiagnosticsAfterClose = register("semantic.diagnostics-after-close",
		"publishes a diagnostic for a document right after the client closed it")
	faultFutureDiagnosticVersion = register("semantic.future-diagnostic-version",
		"publishes diagnostics tagged with a document version the client never sent")
	faultOverlappingQuickFix = register("semantic.overlapping-quickfix",
		"answers codeAction with a quick fix whose two edits overlap")
	faultStaleEditVersion = register("semantic.stale-edit-version",
		"answers rename with a versioned edit for version 0 of a document the client has at a later version")
	faultCompletionEditElsewhere = register("semantic.completion-edit-elsewhere",
		"answers completion with an item whose textEdit range does not contain the request position")
	faultSelectionOutsideRange = register("semantic.selection-outside-range",
		"answers documentSymbol with a symbol whose selectionRange lies outside its range")
	faultHoverRangeElsewhere = register("semantic.hover-range-elsewhere",
		"answers hover with a range that does not contain the hovered position")
	faultTokenDataTruncated = register("semantic.token-data-truncated",
		"answers semanticTokens/full with data whose length is not a multiple of five")
	faultFoldingPastEnd = register("semantic.folding-past-end",
		"answers foldingRange with an endLine past the last line of the document")
)

// semanticFault answers a request the way a semantic fault says. A nil
// value and error means no fault applies.
func (s *server) semanticFault(m *jsonrpc.Message) (jsontext.Value, error) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}
	_ = json.Unmarshal(m.Params, &p)
	uri, _ := json.Marshal(p.TextDocument.URI)
	rng := func(l1, c1, l2, c2 int) string {
		v, _ := json.Marshal(map[string]any{"start": map[string]int{"line": l1, "character": c1}, "end": map[string]int{"line": l2, "character": c2}})
		return string(v)
	}
	switch {
	case m.Method == "textDocument/definition" && s.faults.on(faultPositionInsideSurrogate):
		return jsontext.Value(`{"uri":` + string(uri) + `,"range":` + rng(0, 3, 0, 4) + `}`), nil
	case m.Method == "textDocument/codeAction" && s.faults.on(faultOverlappingQuickFix):
		edits := `[{"range":` + rng(0, 0, 0, 3) + `,"newText":"var"},{"range":` + rng(0, 2, 0, 5) + `,"newText":"y"}]`
		return jsontext.Value(`[{"title":"Fix","kind":"quickfix","edit":{"changes":{` + string(uri) + `:` + edits + `}}}]`), nil
	case m.Method == "textDocument/rename" && s.faults.on(faultStaleEditVersion):
		return jsontext.Value(`{"documentChanges":[{"textDocument":{"uri":` + string(uri) + `,"version":0},"edits":[{"range":` + rng(0, 4, 0, 5) + `,"newText":"y"}]}]}`), nil
	case m.Method == "textDocument/completion" && s.faults.on(faultCompletionEditElsewhere):
		return jsontext.Value(`{"isIncomplete":false,"items":[{"label":"x","textEdit":{"range":` + rng(0, 4, 0, 5) + `,"newText":"x"}}]}`), nil
	case m.Method == "textDocument/documentSymbol" && s.faults.on(faultSelectionOutsideRange):
		return jsontext.Value(`[{"name":"x","kind":13,"range":` + rng(0, 4, 0, 5) + `,"selectionRange":` + rng(1, 0, 1, 1) + `}]`), nil
	case m.Method == "textDocument/hover" && s.faults.on(faultHoverRangeElsewhere):
		return jsontext.Value(`{"contents":{"kind":"plaintext","value":"x"},"range":` + rng(0, 4, 0, 5) + `}`), nil
	case m.Method == "textDocument/semanticTokens/full" && s.faults.on(faultTokenDataTruncated):
		return jsontext.Value(`{"data":[0,0,3,1]}`), nil
	case m.Method == "textDocument/foldingRange" && s.faults.on(faultFoldingPastEnd):
		return jsontext.Value(`[{"startLine":0,"endLine":9}]`), nil
	}
	return nil, nil
}

// faultDiagnostics applies the publishDiagnostics faults to what publish
// is about to send for d.
func (s *server) faultDiagnostics(d *document.Document, p *lsp317.PublishDiagnosticsParams) {
	if s.faults.on(faultDiagnosticOutOfBounds) {
		line := uint32(d.Text().LineCount() + 5) // #nosec G115 -- a lab document's line count
		p.Diagnostics = append(p.Diagnostics, lsp317.Diagnostic{
			Range:   lsp317.Range{Start: lsp317.Position{Line: line}, End: lsp317.Position{Line: line, Character: 1}},
			Message: "lab fault: out of bounds",
		})
	}
	if s.faults.on(faultFutureDiagnosticVersion) {
		p.Version = new(d.Version + 1)
	}
}

// closedDiagnostics are what didClose publishes: nothing, unless the
// diagnostics-after-close fault is on.
func (s *server) closedDiagnostics() []lsp317.Diagnostic {
	if !s.faults.on(faultDiagnosticsAfterClose) {
		return []lsp317.Diagnostic{}
	}
	return []lsp317.Diagnostic{{Message: "lab fault: still here"}}
}
