package transport

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/process"
)

// Mode names a transport in reports and diagnostics.
type Mode string

// Transport modes.
const (
	ModeStdio  Mode = "stdio"
	ModeTCP    Mode = "tcp"
	ModeListen Mode = "tcp-listen"
	ModePipe   Mode = "pipe"
)

// DefaultConnectTimeout bounds how long a TCP mode waits for a connection.
const DefaultConnectTimeout = 10 * time.Second

// Link is an open byte stream to a server together with whatever owns the
// server's lifetime: a child process, an in-process goroutine, or nothing
// when lspdev only dialed a server someone else runs.
type Link struct {
	stream    io.ReadWriteCloser
	proc      *process.Proc
	stop      func(context.Context) error
	closeErr  error
	mode      Mode
	closeOnce sync.Once
}

// Mode reports which transport opened the link.
func (l *Link) Mode() Mode { return l.mode }

// Stream is the raw byte stream. Most callers want Conn instead.
func (l *Link) Stream() io.ReadWriteCloser { return l.stream }

// Process is the server child, or nil when lspdev did not launch one.
func (l *Link) Process() *process.Proc { return l.proc }

// Conn starts a JSON-RPC connection over the stream.
func (l *Link) Conn(opts jsonrpc.Options) *jsonrpc.Conn {
	return jsonrpc.NewConn(l.stream, opts)
}

// Close closes the stream, then shuts down the server behind it: a child
// process goes through process.Proc.Close escalation, and an in-process
// server is stopped and joined. It is safe to call more than once.
func (l *Link) Close(ctx context.Context) error {
	l.closeOnce.Do(func() {
		_ = l.stream.Close()
		var errs []error
		if l.proc != nil {
			errs = append(errs, l.proc.Close(ctx))
		}
		if l.stop != nil {
			errs = append(errs, l.stop(ctx))
		}
		l.closeErr = errors.Join(errs...)
	})
	return l.closeErr
}

// discardStdout drains a TCP-mode server's stdout so a chatty server never
// blocks on a full pipe. The LSP stream is the socket, not stdout.
func discardStdout(p *process.Proc) {
	go func() {
		// stdout drain: ends at EOF when the child exits.
		_, _ = io.Copy(io.Discard, p.Stdout())
	}()
}
