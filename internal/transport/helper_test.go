package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/process"
)

// helperEnv selects a server behaviour when the test binary re-executes
// itself as a child process.
const helperEnv = "LSPDEV_TRANSPORT_HELPER"

func TestMain(m *testing.M) {
	if mode := os.Getenv(helperEnv); mode != "" {
		os.Exit(runHelper(mode, os.Args[1:]))
	}
	os.Exit(m.Run())
}

func runHelper(mode string, args []string) int {
	ctx := context.Background()
	var err error
	switch mode {
	case "stdio-echo":
		err = serveEcho(ctx, stdioRWC{})
	case "dial-echo":
		var c net.Conn
		if c, err = net.Dial("tcp", args[0]); err == nil {
			err = serveEcho(ctx, c)
		}
	case "listen-echo":
		// Start late, so the client's first dials are refused and retried.
		time.Sleep(150 * time.Millisecond)
		var ln net.Listener
		if ln, err = net.Listen("tcp", args[0]); err == nil {
			var c net.Conn
			if c, err = ln.Accept(); err == nil {
				err = serveEcho(ctx, c)
			}
		}
	case "exit-early":
		fmt.Fprint(os.Stderr, "fatal: no workspace")
		return 4
	case "never-connect":
		time.Sleep(time.Hour)
	}
	if err != nil && !errors.Is(err, jsonrpc.ErrClosed) && !errors.Is(err, io.EOF) {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

type stdioRWC struct{}

func (stdioRWC) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdioRWC) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdioRWC) Close() error                { return os.Stdin.Close() }

// serveEcho is the conformance peer: "echo" answers with its params
// unchanged, and a "ping" notification is answered by a "pong"
// notification carrying the same params.
func serveEcho(ctx context.Context, stream io.ReadWriteCloser) error {
	ready := make(chan struct{})
	var conn *jsonrpc.Conn
	conn = jsonrpc.NewConn(stream, jsonrpc.Options{ //nolint:contextcheck // the read loop owns its context; ctx only bounds how long we serve
		Handler: func(hctx context.Context, m *jsonrpc.Message) (any, error) {
			<-ready
			switch m.Method {
			case "echo":
				return m.Params, nil
			case "ping":
				return nil, conn.Notify(hctx, "pong", m.Params)
			}
			return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeMethodNotFound, Message: m.Method}
		},
	})
	close(ready)
	select {
	case <-conn.Done():
	case <-ctx.Done():
		_ = conn.Close()
	}
	return conn.Err()
}

// helperSpec runs the test binary as a server in the given mode.
func helperSpec(t *testing.T, mode string, args ...string) process.Spec {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return process.Spec{
		Argv:        append([]string{exe}, args...),
		Env:         map[string]string{helperEnv: mode},
		GracePeriod: 3 * time.Second,
	}
}

// freeAddr returns a loopback address that was free a moment ago.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}
