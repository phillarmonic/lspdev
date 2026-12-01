package ops

import (
	"context"
	"maps"

	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// documentRequests are asked about a whole document, with no params
// beyond its TextDocumentIdentifier.
var documentRequests = map[string]string{
	"document_symbol": "textDocument/documentSymbol",
	"folding_range":   "textDocument/foldingRange",
	"semantic_tokens": "textDocument/semanticTokens/full",
	"document_link":   "textDocument/documentLink",
	"code_lens":       "textDocument/codeLens",
}

func init() {
	for name, method := range documentRequests {
		register(name, func(ctx context.Context, env Env, o *schema.DocOp) (Output, error) {
			return documentRequest(ctx, env, method, o.Doc, nil)
		})
	}
	register("workspace_symbol", func(ctx context.Context, env Env, o *schema.WorkspaceSymbolOp) (Output, error) {
		res, err := send(ctx, env, "workspace/symbol", map[string]any{"query": o.Query})
		return Output{Result: res}, err
	})
	register("inlay_hint", func(ctx context.Context, env Env, o *schema.RangeOp) (Output, error) {
		r, err := wholeDocument(env, o.Doc)
		if o.Range != nil {
			r, err = env.Range(o.Doc, *o.Range)
		}
		if err != nil {
			return Output{}, err
		}
		return documentRequest(ctx, env, "textDocument/inlayHint", o.Doc, map[string]any{"range": rangeOf(r)})
	})
}

// documentRequest sends method about a document, with extra params.
func documentRequest(ctx context.Context, env Env, method, doc string, extra map[string]any) (Output, error) {
	td, err := textDocument(ctx, env, doc)
	if err != nil {
		return Output{}, err
	}
	params := map[string]any{"textDocument": td}
	maps.Copy(params, extra)
	res, err := send(ctx, env, method, params)
	return Output{Doc: doc, Result: res}, err
}
