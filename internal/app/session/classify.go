package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/process"
)

// stderrTail is how much of the server's stderr a connection error quotes.
const stderrTail = 2048

// Classify gives err its exit class:
//
//   - an error that already has one keeps it;
//   - a JSON-RPC error response is a protocol error;
//   - a connection the server closed, or a server that exited, is a
//     connection error, quoting the end of the server's stderr when lspdev
//     launched it;
//   - a deadline is an incomplete result.
func Classify(err error, proc *process.Proc) error {
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[errclass.Classed](err); ok {
		return err
	}
	if _, ok := errors.AsType[*jsonrpc.ResponseError](err); ok {
		return errclass.Protocol{Err: err}
	}
	if errors.Is(err, jsonrpc.ErrClosed) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) {
		return errclass.Connection{Err: withStderr(fmt.Errorf("the server closed the connection: %w", err), proc)}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errclass.Incomplete{Err: fmt.Errorf("timed out: %w", err)}
	}
	return err
}

func withStderr(err error, proc *process.Proc) error {
	if proc == nil {
		return err
	}
	tail := strings.TrimSpace(proc.Stderr())
	if tail == "" {
		return err
	}
	if len(tail) > stderrTail {
		tail = "..." + tail[len(tail)-stderrTail:]
	}
	return fmt.Errorf("%w\nserver stderr:\n%s", err, tail)
}
