package transport

import (
	"context"
	"errors"
	"io"
	"net"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// Serve runs an in-process server on one end of a pipe. It returns when
// ctx is cancelled or the stream closes.
type Serve func(ctx context.Context, stream io.ReadWriteCloser) error

// Pipe starts serve on one end of an in-memory, synchronous pipe and
// returns a Link to the other end. Closing the link cancels serve's
// context, closes its end, and waits for it to return.
func Pipe(ctx context.Context, serve Serve) *Link {
	client, server := net.Pipe()
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		// in-process server: joined by Link.Close through stop.
		done <- serve(ctx, server)
	}()
	stop := func(stopCtx context.Context) error {
		cancel()
		_ = server.Close()
		select {
		case err := <-done:
			// A server whose connection closed under it, as stop just
			// made it, ended cleanly.
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) || errors.Is(err, context.Canceled) || errors.Is(err, jsonrpc.ErrClosed) {
				return nil
			}
			return err
		case <-stopCtx.Done():
			return stopCtx.Err()
		}
	}
	return &Link{mode: ModePipe, stream: client, stop: stop}
}
