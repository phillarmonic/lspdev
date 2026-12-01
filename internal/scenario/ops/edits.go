package ops

import (
	"context"
	json "encoding/json/v2"

	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

func init() {
	register("rename", rename)
	register("formatting", formatting)
}

// rename asks for the edit that renames the symbol at a position. With
// apply, the edit is applied to the workspace, as an editor does once the
// user confirms the new name.
func rename(ctx context.Context, env Env, o *schema.RenameOp) (Output, error) {
	out, err := positionRequest(ctx, env, "textDocument/rename", o.Doc, o.At, map[string]any{"newName": o.NewName})
	if err != nil || !o.Apply {
		return out, err
	}
	var edit any
	if uerr := json.Unmarshal(out.Result, &edit); uerr != nil {
		return out, uerr
	}
	if edit == nil {
		return out, &Failure{Msg: "the server answered no edit, so there is nothing to apply"}
	}
	return out, applyAction(ctx, env, map[string]any{"title": "rename to " + o.NewName, "edit": edit})
}

// formatting asks for formatting edits for the document, or for one
// range of it with rangeFormatting. The edits are the result; nothing
// is applied.
func formatting(ctx context.Context, env Env, o *schema.FormattingOp) (Output, error) {
	insertSpaces := o.Options.InsertSpaces == nil || *o.Options.InsertSpaces
	tabSize := o.Options.TabSize
	if tabSize == 0 {
		tabSize = 4
	}
	extra := map[string]any{"options": map[string]any{"tabSize": tabSize, "insertSpaces": insertSpaces}}
	if o.Range == nil {
		return documentRequest(ctx, env, "textDocument/formatting", o.Doc, extra)
	}
	r, err := env.Range(o.Doc, *o.Range)
	if err != nil {
		return Output{}, err
	}
	extra["range"] = rangeOf(r)
	return documentRequest(ctx, env, "textDocument/rangeFormatting", o.Doc, extra)
}
