package testkit

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"sync"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/process"
	"github.com/phillarmonic/lspdev/internal/transport"
)

const labURI = "file:///lab/main.lab"

// labDoc has a definition, a use, an undefined name, a comment with a
// non-BMP character, and a line the formatter rewrites.
const labDoc = "let x=1   \nlet y = x + z # 𝄞 note\ny\n"

// session is a minimal hand-driven client for the lab server tests. It
// records server-to-client traffic and accepts every workspace/applyEdit.
type session struct {
	t       *testing.T
	link    *transport.Link
	conn    *jsonrpc.Conn
	inbound []*jsonrpc.Message
	mu      sync.Mutex
}

func startLab(t *testing.T, spec process.Spec) *session {
	t.Helper()
	link, err := transport.Stdio(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	s := &session{t: t, link: link}
	s.conn = link.Conn(jsonrpc.Options{
		RequestTimeout: 10 * time.Second,
		Handler: func(_ context.Context, m *jsonrpc.Message) (any, error) {
			s.mu.Lock()
			s.inbound = append(s.inbound, m)
			s.mu.Unlock()
			if m.Method == "workspace/applyEdit" {
				return map[string]bool{"applied": true}, nil
			}
			// Notifications ignore the result; requests get null.
			return struct{}{}, nil
		},
	})
	t.Cleanup(func() {
		_ = s.conn.Close()
		_ = link.Close(context.Background())
	})
	return s
}

// call sends a request and fails the test on an error response.
func (s *session) call(method string, params any) jsontext.Value {
	s.t.Helper()
	m, err := s.conn.Call(s.t.Context(), method, params)
	if err != nil {
		s.t.Fatalf("%s: %v", method, err)
	}
	return m.Result
}

func (s *session) notify(method string, params any) {
	s.t.Helper()
	if err := s.conn.Notify(s.t.Context(), method, params); err != nil {
		s.t.Fatalf("%s: %v", method, err)
	}
}

// received returns the inbound messages named method seen so far.
func (s *session) received(method string) []*jsonrpc.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*jsonrpc.Message
	for _, m := range s.inbound {
		if m.Method == method {
			out = append(out, m)
		}
	}
	return out
}

// waitFor polls for an inbound message, since notifications arrive on the
// server's schedule.
func (s *session) waitFor(method string) *jsonrpc.Message {
	s.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if got := s.received(method); len(got) > 0 {
			return got[len(got)-1]
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.t.Fatalf("no %s from the server", method)
	return nil
}

// open initializes with caps and opens labDoc.
func (s *session) open(caps map[string]any) jsontext.Value {
	s.t.Helper()
	res := s.call("initialize", map[string]any{
		"processId":    nil,
		"rootUri":      nil,
		"capabilities": caps,
	})
	s.notify("initialized", map[string]any{})
	s.notify("textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{"uri": labURI, "languageId": "lab", "version": 1, "text": labDoc},
	})
	return res
}

// shutdown runs shutdown and exit and returns the server's exit code.
func (s *session) shutdown() int {
	s.t.Helper()
	s.call("shutdown", nil)
	s.notify("exit", nil)
	p := s.link.Process()
	select {
	case <-p.Done():
	case <-time.After(10 * time.Second):
		s.t.Fatal("lab server did not exit")
	}
	return p.ExitCode()
}

func decodeJSON[T any](t *testing.T, v jsontext.Value) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(v, &out); err != nil {
		t.Fatalf("decode %s: %v", v, err)
	}
	return out
}
