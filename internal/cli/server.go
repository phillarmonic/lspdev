package cli

import (
	"context"
	"io"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
)

// withSession opens a session on t, runs fn, and closes the session with
// shutdown and exit. fn's result is printed only when the whole run,
// closing included, succeeded in JSON mode; in human mode it is printed
// whenever fn succeeded.
func withSession(env *Env, command string, t session.Target, ctx context.Context, fn func(*session.Session) (any, func(io.Writer) error, error)) error {
	s, err := session.Open(ctx, t, client.Config{})
	if err != nil {
		return err
	}
	result, human, err := fn(s)
	if err != nil {
		s.Abort(ctx)
		return err
	}
	_, closeErr := s.Close(ctx)
	return emit(env, command, result, human, closeErr)
}
