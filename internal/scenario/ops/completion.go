package ops

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"

	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

func init() { register("completion", completion) }

// completion asks for completion at a position. With a trigger
// character the request says it was typed, as an editor does. With
// resolve, every item is sent to completionItem/resolve and replaced by
// the answer, so assertions see what the editor would show once the
// user lands on each item.
func completion(ctx context.Context, env Env, o *schema.CompletionOp) (Output, error) {
	trigger := map[string]any{"triggerKind": 1}
	if o.TriggerCharacter != "" {
		trigger = map[string]any{"triggerKind": 2, "triggerCharacter": o.TriggerCharacter}
	}
	out, err := positionRequest(ctx, env, "textDocument/completion", o.Doc, o.At, map[string]any{"context": trigger})
	if err != nil || !o.Resolve {
		return out, err
	}
	if rerr := require(env, "completionItem/resolve"); rerr != nil {
		return out, rerr
	}
	var result any
	if uerr := json.Unmarshal(out.Result, &result); uerr != nil {
		return out, uerr
	}
	items := completionItems(result)
	for i, item := range items {
		resolved, rerr := env.Client().Request[jsontext.Value](ctx, "completionItem/resolve", item)
		if rerr != nil {
			return out, rerr
		}
		var v any
		if uerr := json.Unmarshal(resolved, &v); uerr != nil {
			return out, uerr
		}
		items[i] = v
	}
	out.Result, err = json.Marshal(result)
	return out, err
}

// completionItems is the item list of a completion result, which is a
// list or a CompletionList. Changing an element changes the result.
func completionItems(result any) []any {
	switch r := result.(type) {
	case []any:
		return r
	case map[string]any:
		items, _ := r["items"].([]any)
		return items
	}
	return nil
}
