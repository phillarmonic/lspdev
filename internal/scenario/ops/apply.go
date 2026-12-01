package ops

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
	"github.com/phillarmonic/lspdev/internal/workspace"
)

// applyAction does what an editor does when the user picks a code
// action: it applies the action's edit to the workspace, then runs its
// command, whose workspace/applyEdit requests the client applies as they
// come. Each applied edit reaches the server as didChange.
func applyAction(ctx context.Context, env Env, action map[string]any) error {
	title, _ := action["title"].(string)
	if raw, ok := action["edit"]; ok {
		var edit lsp318.WorkspaceEdit
		b, err := json.Marshal(raw)
		if err == nil {
			err = json.Unmarshal(b, &edit)
		}
		if err != nil {
			return &Failure{Msg: fmt.Sprintf("the action's edit is not a WorkspaceEdit: %v", err)}
		}
		rec, err := env.Client().ApplyEdit(ctx, title, edit)
		if !rec.Applied {
			return refused(rec.Err)
		}
		if err != nil {
			return err
		}
	}
	cmd, ok := action["command"].(map[string]any)
	if !ok {
		return nil
	}
	if err := require(env, "workspace/executeCommand"); err != nil {
		return err
	}
	before := len(env.Client().AppliedEdits())
	params := map[string]any{"command": cmd["command"]}
	if args, ok := cmd["arguments"]; ok {
		params["arguments"] = args
	}
	if _, err := send(ctx, env, "workspace/executeCommand", params); err != nil {
		return err
	}
	for _, rec := range env.Client().AppliedEdits()[before:] {
		if !rec.Applied {
			return refused(rec.Err)
		}
	}
	return nil
}

// refused explains an edit the workspace would not apply. An edit the
// specification calls the server's fault names the conformance rule it
// breaks, which the case's conformance report also lists.
func refused(err error) error {
	rule := ""
	if _, ok := errors.AsType[*document.OverlapError](err); ok {
		rule = "LSP-SEM-004"
	}
	if _, ok := errors.AsType[*workspace.StaleVersionError](err); ok {
		rule = "LSP-SEM-005"
	}
	if rule != "" {
		return &Failure{Msg: fmt.Sprintf("the server's edit breaks %s, so it was not applied: %v", rule, err)}
	}
	return &Failure{Msg: fmt.Sprintf("the edit could not be applied: %v", err)}
}
