package transport

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/process"
)

// DefaultRetryInterval is the pause between refused TCP dials.
const DefaultRetryInterval = 50 * time.Millisecond

// DialFunc dials a network address. net.Dialer.DialContext fits it.
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// ConnectOptions configure TCPConnect.
type ConnectOptions struct {
	// Dial replaces the system dialer, for tests.
	Dial DialFunc
	// Server, when set, is launched first; lspdev then dials it until it
	// accepts or exits.
	Server *process.Spec
	// Timeout bounds the whole connect, retries included.
	Timeout time.Duration
	// RetryInterval is the pause between refused dials.
	RetryInterval time.Duration
}

// TCPConnect dials addr ("host:port"), retrying until the server accepts
// or the timeout passes. A server that is still starting usually refuses
// the first few dials, so a refusal is not final until the deadline.
func TCPConnect(ctx context.Context, addr string, opts ConnectOptions) (*Link, error) {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return nil, errclass.Usage{Err: err, Msg: "--tcp wants host:port"}
	}
	var proc *process.Proc
	if opts.Server != nil {
		p, err := process.Start(ctx, *opts.Server)
		if err != nil {
			return nil, err
		}
		discardStdout(p)
		proc = p
	}
	conn, err := dialUntil(ctx, addr, opts, proc)
	if err != nil {
		if proc != nil {
			_ = proc.Close(context.WithoutCancel(ctx))
		}
		return nil, err
	}
	return &Link{mode: ModeTCP, stream: conn, proc: proc}, nil
}

func dialUntil(ctx context.Context, addr string, opts ConnectOptions, proc *process.Proc) (net.Conn, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultConnectTimeout
	}
	retry := opts.RetryInterval
	if retry <= 0 {
		retry = DefaultRetryInterval
	}
	dial := opts.Dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	deadline := time.Now().Add(timeout)
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	var exited <-chan struct{}
	if proc != nil {
		exited = proc.Done()
	}
	var last error
	timedOut := func() error {
		return errclass.Connection{Err: fmt.Errorf("connect to %s: no connection within %v: %w", addr, timeout, last)}
	}
	for {
		// A retry that wakes exactly at the deadline must not dial again.
		if last != nil && !time.Now().Before(deadline) {
			return nil, timedOut()
		}
		conn, err := dial(ctx, "tcp", addr)
		if err == nil {
			return conn, nil
		}
		last = err
		timer := time.NewTimer(retry)
		select {
		case <-timer.C:
		case <-exited:
			timer.Stop()
			return nil, serverExited(proc, addr)
		case <-ctx.Done():
			timer.Stop()
			return nil, timedOut()
		}
	}
}

// serverExited explains a launched server that died before it connected,
// carrying its stderr tail.
func serverExited(proc *process.Proc, addr string) error {
	if err := proc.Wait(); err != nil {
		return err
	}
	return errclass.Connection{Err: &process.Error{
		Op:     "exit",
		Err:    fmt.Errorf("server exited before a connection on %s", addr),
		Stderr: proc.Stderr(),
	}}
}
