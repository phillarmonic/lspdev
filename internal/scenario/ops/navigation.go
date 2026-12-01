package ops

import (
	"context"
	"maps"

	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// positional are the requests asked about one position with no params
// beyond TextDocumentPositionParams.
var positional = map[string]string{
	"hover":              "textDocument/hover",
	"definition":         "textDocument/definition",
	"declaration":        "textDocument/declaration",
	"type_definition":    "textDocument/typeDefinition",
	"implementation":     "textDocument/implementation",
	"document_highlight": "textDocument/documentHighlight",
	"prepare_rename":     "textDocument/prepareRename",
}

func init() {
	for name, method := range positional {
		register(name, func(ctx context.Context, env Env, o *schema.PositionOp) (Output, error) {
			return positionRequest(ctx, env, method, o.Doc, o.At, nil)
		})
	}
	register("signature_help", func(ctx context.Context, env Env, o *schema.PositionOp) (Output, error) {
		// An explicit invocation, as a user asking for help would make.
		return positionRequest(ctx, env, "textDocument/signatureHelp", o.Doc, o.At,
			map[string]any{"context": map[string]any{"triggerKind": 1, "isRetrigger": false}})
	})
	register("references", func(ctx context.Context, env Env, o *schema.ReferencesOp) (Output, error) {
		include := o.IncludeDeclaration == nil || *o.IncludeDeclaration
		return positionRequest(ctx, env, "textDocument/references", o.Doc, o.At,
			map[string]any{"context": map[string]any{"includeDeclaration": include}})
	})
}

// positionRequest sends method at a position, with extra params.
func positionRequest(ctx context.Context, env Env, method, doc string, ref schema.PositionRef, extra map[string]any) (Output, error) {
	params, err := at(ctx, env, doc, ref)
	if err != nil {
		return Output{}, err
	}
	maps.Copy(params, extra)
	res, err := send(ctx, env, method, params)
	return Output{Doc: doc, Result: res}, err
}
