package transport

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// TestEchoConformance runs one conformance check over every transport:
// concurrent requests round-trip byte for byte, a server-initiated
// notification arrives, and closing the link leaves nothing running.
func TestEchoConformance(t *testing.T) {
	cases := []struct {
		open func(t *testing.T) (*Link, error)
		name string
	}{
		{name: "stdio", open: func(t *testing.T) (*Link, error) {
			return Stdio(t.Context(), helperSpec(t, "stdio-echo"))
		}},
		{name: "tcp", open: func(t *testing.T) (*Link, error) {
			addr := serveInProcess(t)
			return TCPConnect(t.Context(), addr, ConnectOptions{})
		}},
		{name: "tcp-launched", open: func(t *testing.T) (*Link, error) {
			addr := freeAddr(t)
			spec := helperSpec(t, "listen-echo", addr)
			return TCPConnect(t.Context(), addr, ConnectOptions{Server: &spec})
		}},
		{name: "tcp-listen", open: func(t *testing.T) (*Link, error) {
			spec := helperSpec(t, "dial-echo", "127.0.0.1:{port}")
			return TCPListen(t.Context(), spec, ListenOptions{})
		}},
		{name: "pipe", open: func(t *testing.T) (*Link, error) {
			return Pipe(t.Context(), serveEcho), nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			link, err := tc.open(t)
			if err != nil {
				t.Fatal(err)
			}
			runEchoConformance(t, link)
		})
	}
}

func runEchoConformance(t *testing.T, link *Link) {
	t.Helper()
	pong := make(chan []byte, 1)
	conn := link.Conn(jsonrpc.Options{
		RequestTimeout: 10 * time.Second,
		Handler: func(_ context.Context, m *jsonrpc.Message) (any, error) {
			if m.Method == "pong" {
				pong <- m.Params
			}
			// The result of a notification handler is discarded.
			return struct{}{}, nil
		},
	})
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			params := map[string]any{"i": i, "text": fmt.Sprintf("héllo 𝄞 %d", i)}
			want, _ := json.Marshal(params, json.Deterministic(true))
			m, err := conn.Call(t.Context(), "echo", params)
			if err != nil {
				t.Errorf("echo %d: %v", i, err)
				return
			}
			if string(m.Result) != string(want) {
				t.Errorf("echo %d: got %s, want %s", i, m.Result, want)
			}
		})
	}
	wg.Wait()
	if err := conn.Notify(t.Context(), "ping", map[string]string{"n": "1"}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-pong:
		if string(got) != `{"n":"1"}` {
			t.Fatalf("pong %s", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no pong")
	}
	_ = conn.Close()
	if err := link.Close(t.Context()); err != nil {
		t.Fatalf("close %s link: %v", link.Mode(), err)
	}
	if p := link.Process(); p != nil {
		select {
		case <-p.Done():
		default:
			t.Fatalf("%s server still running after Close", link.Mode())
		}
	}
}

// serveInProcess listens on loopback and serves echo on the first
// connection, standing in for a server someone else already runs.
func serveInProcess(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		_ = serveEcho(context.Background(), c)
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	return ln.Addr().String()
}
