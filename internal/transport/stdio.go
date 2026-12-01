package transport

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/phillarmonic/lspdev/internal/process"
)

// Stdio launches the server and speaks LSP over its stdin and stdout.
func Stdio(ctx context.Context, spec process.Spec) (*Link, error) {
	p, err := process.Start(ctx, spec)
	if err != nil {
		return nil, err
	}
	return &Link{mode: ModeStdio, stream: stdioStream{r: p.Stdout(), w: p.Stdin()}, proc: p}, nil
}

// stdioStream joins a child's stdout and stdin into one stream.
type stdioStream struct {
	r io.ReadCloser
	w io.WriteCloser
}

func (s stdioStream) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if errors.Is(err, os.ErrClosed) {
		// Our own Close raced the read; report it the way io.Pipe does.
		err = io.ErrClosedPipe
	}
	return n, err
}

func (s stdioStream) Write(p []byte) (int, error) { return s.w.Write(p) }

// Close ends both directions: stdin so a server that watches for EOF can
// exit, stdout so a reader blocked on a silent server returns.
func (s stdioStream) Close() error {
	return errors.Join(s.w.Close(), s.r.Close())
}
