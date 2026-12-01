package ops

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"slices"

	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

func init() { register("execute_command", executeCommand) }

// executeCommand runs a command the server lists in
// executeCommandProvider.commands. Arguments are sent as written, after
// ${...} expansion.
func executeCommand(ctx context.Context, env Env, o *schema.ExecuteCommandOp) (Output, error) {
	const method = "workspace/executeCommand"
	if err := require(env, method); err != nil {
		return Output{}, err
	}
	if cmds := env.Planner().Commands(); !slices.Contains(cmds, o.Command) {
		return Output{}, &CapabilityError{Method: method, Spec: env.Spec(), Detail: fmt.Sprintf("executeCommandProvider.commands does not list %q; it lists %q", o.Command, cmds)}
	}
	params := map[string]any{"command": o.Command}
	if len(o.Arguments) > 0 {
		raw, err := env.Expand(o.Arguments)
		if err != nil {
			return Output{}, err
		}
		var args []any
		if err := json.Unmarshal(raw, &args); err != nil {
			return Output{}, fmt.Errorf("arguments: %w", err)
		}
		params["arguments"] = args
	}
	res, err := send(ctx, env, method, params)
	if len(res) == 0 {
		res = jsontext.Value("null")
	}
	return Output{Result: res}, err
}
