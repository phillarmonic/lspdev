package ops

import (
	"testing"

	"github.com/phillarmonic/lspdev/internal/client"
)

func TestStreamOptionsComeFromTheMetaModel(t *testing.T) {
	tests := map[string]client.StreamOptions{
		"textDocument/references":     {Partial: true, WorkDone: true},
		"textDocument/documentSymbol": {Partial: true, WorkDone: true},
		"textDocument/hover":          {WorkDone: true},
		// Its partial result is SemanticTokensPartialResult, not a list.
		"textDocument/semanticTokens/full": {WorkDone: true},
		"completionItem/resolve":           {},
		"workspace/executeCommand":         {WorkDone: true},
	}
	for method, want := range tests {
		if got := streamOptions("3.17", method); got != want {
			t.Errorf("%s = %+v, want %+v", method, got, want)
		}
	}
}
