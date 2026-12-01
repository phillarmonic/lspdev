package transport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/process"
)

// PortPlaceholder is replaced in server argv by the port lspdev listens on.
const PortPlaceholder = "{port}"

// ListenOptions configure TCPListen.
type ListenOptions struct {
	// Host is the address to listen on; empty means 127.0.0.1.
	Host string
	// Timeout bounds the wait for the server to connect back.
	Timeout time.Duration
}

// TCPListen listens on a free port, launches the server with {port} in its
// argv replaced by that port, and waits for the server to connect back.
// The first connection wins and the listener closes after it.
func TCPListen(ctx context.Context, spec process.Spec, opts ListenOptions) (*Link, error) {
	if !slices.ContainsFunc(spec.Argv, func(a string) bool { return strings.Contains(a, PortPlaceholder) }) {
		return nil, errclass.Usage{Msg: "--listen needs " + PortPlaceholder + " in the server command, so the server learns where to connect"}
	}
	host := opts.Host
	if host == "" {
		host = "127.0.0.1"
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultConnectTimeout
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return nil, errclass.Connection{Err: fmt.Errorf("listen on %s: %w", host, err)}
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	spec.Argv = SubstitutePort(spec.Argv, port)
	proc, err := process.Start(ctx, spec)
	if err != nil {
		return nil, err
	}
	discardStdout(proc)
	conn, err := acceptOne(ctx, ln, proc, timeout)
	if err != nil {
		_ = proc.Close(context.WithoutCancel(ctx))
		return nil, err
	}
	return &Link{mode: ModeListen, stream: conn, proc: proc}, nil
}

// SubstitutePort returns argv with every {port} replaced by port.
func SubstitutePort(argv []string, port int) []string {
	out := make([]string, len(argv))
	p := strconv.Itoa(port)
	for i, a := range argv {
		out[i] = strings.ReplaceAll(a, PortPlaceholder, p)
	}
	return out
}

func acceptOne(ctx context.Context, ln net.Listener, proc *process.Proc, timeout time.Duration) (net.Conn, error) {
	type accepted struct {
		conn net.Conn
		err  error
	}
	ch := make(chan accepted, 1)
	go func() {
		// accept: ends when a client connects or the deferred ln.Close runs.
		c, err := ln.Accept()
		ch <- accepted{c, err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case a := <-ch:
		if a.err != nil {
			return nil, errclass.Connection{Err: fmt.Errorf("accept on %s: %w", ln.Addr(), a.err)}
		}
		return a.conn, nil
	case <-proc.Done():
		return nil, serverExited(proc, ln.Addr().String())
	case <-timer.C:
		return nil, errclass.Connection{Err: &process.Error{
			Op:     "connect",
			Err:    fmt.Errorf("server did not connect to %s within %v", ln.Addr(), timeout),
			Stderr: proc.Stderr(),
		}}
	case <-ctx.Done():
		return nil, errclass.Connection{Err: errors.Join(errors.New("waiting for the server to connect"), ctx.Err())}
	}
}
