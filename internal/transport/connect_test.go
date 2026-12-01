package transport

import (
	"context"
	"errors"
	"net"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/process"
)

func refused(context.Context, string, string) (net.Conn, error) {
	return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
}

func TestConnectTimeoutAfterRefusals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		attempts := 0
		dial := func(ctx context.Context, n, a string) (net.Conn, error) {
			attempts++
			return refused(ctx, n, a)
		}
		start := time.Now()
		_, err := TCPConnect(t.Context(), "127.0.0.1:9", ConnectOptions{
			Dial: dial, Timeout: 2 * time.Second, RetryInterval: 100 * time.Millisecond,
		})
		if errclass.ExitCode(err) != errclass.ExitConnection {
			t.Fatalf("exit %d, err %v", errclass.ExitCode(err), err)
		}
		if !errors.Is(err, syscall.ECONNREFUSED) || !strings.Contains(err.Error(), "within 2s") {
			t.Fatalf("err %v", err)
		}
		if elapsed := time.Since(start); elapsed != 2*time.Second {
			t.Fatalf("gave up after %v", elapsed)
		}
		if attempts != 20 {
			t.Fatalf("attempts %d", attempts)
		}
	})
}

func TestConnectTimeoutOnHangingDial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		start := time.Now()
		_, err := TCPConnect(t.Context(), "example.invalid:7000", ConnectOptions{Dial: dial, Timeout: 5 * time.Second})
		if errclass.ExitCode(err) != errclass.ExitConnection {
			t.Fatalf("exit %d, err %v", errclass.ExitCode(err), err)
		}
		if elapsed := time.Since(start); elapsed != 5*time.Second {
			t.Fatalf("gave up after %v", elapsed)
		}
	})
}

func TestConnectRetriesUntilAccepted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		attempts := 0
		var server net.Conn
		dial := func(ctx context.Context, n, a string) (net.Conn, error) {
			attempts++
			if attempts < 3 {
				return refused(ctx, n, a)
			}
			client, s := net.Pipe()
			server = s
			return client, nil
		}
		start := time.Now()
		link, err := TCPConnect(t.Context(), "127.0.0.1:9", ConnectOptions{Dial: dial, RetryInterval: time.Second})
		if err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(start); elapsed != 2*time.Second {
			t.Fatalf("connected after %v", elapsed)
		}
		if link.Mode() != ModeTCP || link.Process() != nil {
			t.Fatalf("mode %s, process %v", link.Mode(), link.Process())
		}
		_ = server.Close()
		_ = link.Close(t.Context())
	})
}

func TestConnectRejectsBadAddress(t *testing.T) {
	_, err := TCPConnect(t.Context(), "localhost", ConnectOptions{})
	if errclass.ExitCode(err) != errclass.ExitUsage {
		t.Fatalf("exit %d, err %v", errclass.ExitCode(err), err)
	}
}

func TestConnectLaunchedServerExitsEarly(t *testing.T) {
	spec := helperSpec(t, "exit-early")
	_, err := TCPConnect(t.Context(), freeAddr(t), ConnectOptions{Server: &spec})
	assertServerDied(t, err)
}

func TestListenRequiresPortPlaceholder(t *testing.T) {
	_, err := TCPListen(t.Context(), helperSpec(t, "dial-echo", "127.0.0.1:7000"), ListenOptions{})
	if errclass.ExitCode(err) != errclass.ExitUsage {
		t.Fatalf("exit %d, err %v", errclass.ExitCode(err), err)
	}
}

func TestListenServerExitsEarly(t *testing.T) {
	_, err := TCPListen(t.Context(), helperSpec(t, "exit-early", "--port={port}"), ListenOptions{})
	assertServerDied(t, err)
}

func TestListenServerNeverConnects(t *testing.T) {
	spec := helperSpec(t, "never-connect", "{port}")
	spec.GracePeriod = 100 * time.Millisecond
	_, err := TCPListen(t.Context(), spec, ListenOptions{Timeout: 300 * time.Millisecond})
	if errclass.ExitCode(err) != errclass.ExitConnection || !strings.Contains(err.Error(), "did not connect") {
		t.Fatalf("exit %d, err %v", errclass.ExitCode(err), err)
	}
}

func TestSubstitutePort(t *testing.T) {
	got := SubstitutePort([]string{"srv", "--port", "{port}", "--addr=127.0.0.1:{port}", "plain"}, 4711)
	want := "srv --port 4711 --addr=127.0.0.1:4711 plain"
	if strings.Join(got, " ") != want {
		t.Fatalf("got %q", got)
	}
}

func assertServerDied(t *testing.T, err error) {
	t.Helper()
	if errclass.ExitCode(err) != errclass.ExitConnection {
		t.Fatalf("exit %d, err %v", errclass.ExitCode(err), err)
	}
	perr, ok := errors.AsType[*process.Error](err)
	if !ok || perr.Stderr != "fatal: no workspace" {
		t.Fatalf("err %v", err)
	}
}
