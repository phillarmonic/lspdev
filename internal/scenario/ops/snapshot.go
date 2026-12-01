package ops

import (
	"context"
	json "encoding/json/v2"

	"github.com/phillarmonic/lspdev/internal/scenario/schema"
	"github.com/phillarmonic/lspdev/internal/snapshot"
)

func init() { register("snapshot", snapshotOp) }

// snapshotOp records the server's interface as the case sees it now, in
// the form `lspdev snapshot` writes. It does not wait for the server to
// settle: earlier steps have given it time, and a step that needs a late
// registration can wait for diagnostics first. A golden assertion on the
// result locks the interface in a suite.
func snapshotOp(_ context.Context, env Env, _ *schema.SnapshotOp) (Output, error) {
	s, err := snapshot.FromClient(env.Client(), env.Spec(), env.Profile())
	if err != nil {
		return Output{}, err
	}
	v, err := snapshot.Value(s)
	if err != nil {
		return Output{}, err
	}
	b, err := json.Marshal(v, json.Deterministic(true))
	return Output{Result: b}, err
}
