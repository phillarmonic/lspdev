// Package inspect starts a server, records what it advertises, and shuts
// it down cleanly.
package inspect

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"sync/atomic"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// DefaultQuiet is how long inspect waits for the server to go quiet after
// initialized, so registrations sent then make the report.
const DefaultQuiet = 200 * time.Millisecond

// Report is what inspect prints.
type Report struct {
	ServerInfo    *ServerInfo           `json:"serverInfo,omitzero"`
	Capabilities  jsontext.Value        `json:"capabilities"`
	Spec          string                `json:"spec"`
	ClientProfile string                `json:"clientProfile"`
	Encoding      document.Encoding     `json:"positionEncoding"`
	Registrations []client.Registration `json:"registrations"`
	Messages      []client.Message      `json:"messages"`
	Timing        session.Timing        `json:"timing"`
	Exit          client.ExitStatus     `json:"exit"`
}

// ServerInfo is the server's self-description from initialize.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version,omitzero"`
}

// Run opens a session, waits for the server to go quiet for quiet (zero
// means DefaultQuiet), and closes the session cleanly.
func Run(ctx context.Context, t session.Target, quiet time.Duration) (*Report, error) {
	if quiet <= 0 {
		quiet = DefaultQuiet
	}
	var last atomic.Int64
	last.Store(time.Now().UnixNano())
	cfg := client.Config{Tap: func(e jsonrpc.Event) {
		if e.Direction == jsonrpc.Inbound {
			last.Store(time.Now().UnixNano())
		}
	}}
	s, err := session.Open(ctx, t, cfg)
	if err != nil {
		return nil, err
	}
	if err = waitQuiet(ctx, &last, quiet); err != nil {
		s.Abort(ctx)
		return nil, session.Classify(err, nil)
	}
	c := s.Client
	res := c.InitializeResult()
	r := &Report{
		Capabilities:  capabilities(c.RawInitializeResult()),
		Spec:          t.Spec,
		ClientProfile: t.Client,
		Encoding:      c.Encoding(),
		Registrations: c.Registrations(),
		Messages:      c.Messages(),
	}
	if res.ServerInfo != nil {
		r.ServerInfo = &ServerInfo{Name: res.ServerInfo.Name}
		if res.ServerInfo.Version != nil {
			r.ServerInfo.Version = *res.ServerInfo.Version
		}
	}
	r.Exit, err = s.Close(ctx)
	r.Timing = s.Timing
	return r, err
}

// waitQuiet returns once no message has arrived for quiet.
func waitQuiet(ctx context.Context, last *atomic.Int64, quiet time.Duration) error {
	for {
		idle := time.Since(time.Unix(0, last.Load()))
		if idle >= quiet {
			return nil
		}
		t := time.NewTimer(quiet - idle)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		}
	}
}

// capabilities pulls the capabilities object out of the raw initialize
// result, exactly as the server sent it.
func capabilities(raw jsontext.Value) jsontext.Value {
	dec := jsontext.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.ReadToken(); err != nil {
		return nil
	}
	for dec.PeekKind() != '}' {
		tok, err := dec.ReadToken()
		if err != nil {
			return nil
		}
		name := tok.String()
		v, err := dec.ReadValue()
		if err != nil {
			return nil
		}
		if name == "capabilities" {
			return append(jsontext.Value(nil), v...)
		}
	}
	return nil
}
