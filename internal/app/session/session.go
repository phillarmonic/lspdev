// Package session opens one lspdev session against a server described by
// a Target, the shared first and last step of every command that talks to
// a server.
package session

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"io"
	"time"

	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/process"
	"github.com/phillarmonic/lspdev/internal/transport"
)

// Target is the server to run and how to talk to it.
type Target struct {
	// StderrTee receives the server's stderr as it arrives, when set.
	StderrTee io.Writer
	// Monitor, when set, watches every session opened from the target.
	Monitor Monitor
	Env     map[string]string
	// Serve runs the server in this process instead of starting one: it
	// serves one end of an in-memory pipe, and Argv and Transport are
	// ignored. Each session calls it again for a fresh server.
	Serve transport.Serve
	Dir   string
	// Transport is stdio, tcp, or listen; empty means stdio.
	Transport string
	// Address is host:port for tcp.
	Address string
	Spec    string
	Client  string
	// Root is the workspace root directory; empty sends no root.
	Root        string
	Argv        []string
	Settings    jsontext.Value
	InitOptions jsontext.Value
	// ConnectTimeout bounds a TCP connect; zero uses the transport default.
	ConnectTimeout time.Duration
}

// Timing records how long the session's lifecycle steps took. JSON
// carries each as fractional milliseconds.
type Timing struct {
	Connect    time.Duration
	Initialize time.Duration
	Shutdown   time.Duration
	Exit       time.Duration
}

// MarshalJSON writes {"connectMs":..,"initializeMs":..,"shutdownMs":..,"exitMs":..}.
func (t Timing) MarshalJSON() ([]byte, error) {
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	return json.Marshal(struct {
		Connect    float64 `json:"connectMs"`
		Initialize float64 `json:"initializeMs"`
		Shutdown   float64 `json:"shutdownMs"`
		Exit       float64 `json:"exitMs"`
	}{ms(t.Connect), ms(t.Initialize), ms(t.Shutdown), ms(t.Exit)})
}

// Session is a started client plus what it took to start it.
type Session struct {
	Client *client.Client
	end    func(Timing, *process.Proc)
	Timing Timing
}

// Open launches or connects to the server and runs initialize and
// initialized. Errors carry their exit class: a server that cannot be
// started or reached is a connection error, and a malformed initialize
// answer is a protocol error.
func Open(ctx context.Context, t Target, cfg client.Config) (*Session, error) {
	cfg.Cell = clientprofile.Cell{Profile: t.Client, Spec: t.Spec}
	if t.Root != "" {
		cfg.RootURI = FileURI(t.Root)
	}
	cfg.Settings, cfg.InitializationOptions = t.Settings, t.InitOptions
	var end func(Timing, *process.Proc)
	if t.Monitor != nil {
		var tap func(jsonrpc.Event)
		tap, end = t.Monitor.Begin()
		cfg.Tap = both(cfg.Tap, tap)
	}
	start := time.Now()
	link, err := t.link(ctx)
	if err != nil {
		if end != nil {
			end(Timing{}, nil)
		}
		return nil, Classify(err, nil)
	}
	s := &Session{Timing: Timing{Connect: time.Since(start)}, end: end}
	if s.Client, err = client.New(link, cfg); err != nil { //nolint:contextcheck // the read loop lives as long as the link, not this call
		_ = link.Close(context.WithoutCancel(ctx))
		if end != nil {
			end(s.Timing, link.Process())
		}
		return nil, err
	}
	start = time.Now()
	if _, err = s.Client.Start(ctx); err != nil {
		err = Classify(err, link.Process())
		_ = s.Client.Close(context.WithoutCancel(ctx))
		s.finish()
		return nil, fmt.Errorf("initialize: %w", err)
	}
	s.Timing.Initialize = time.Since(start)
	return s, nil
}

// Link starts or reaches the server and returns the raw byte stream to
// it, with no LSP session on top, for callers such as the proxy that
// speak for a client of their own. Errors carry their exit class.
func (t Target) Link(ctx context.Context) (*transport.Link, error) {
	l, err := t.link(ctx)
	if err != nil {
		return nil, Classify(err, nil)
	}
	return l, nil
}

func (t Target) link(ctx context.Context) (*transport.Link, error) {
	if t.Serve != nil {
		return transport.Pipe(ctx, t.Serve), nil
	}
	spec := process.Spec{Argv: t.Argv, Dir: t.Dir, Env: t.Env, StderrTee: t.StderrTee}
	switch t.Transport {
	case "", "stdio":
		if len(t.Argv) == 0 {
			return nil, errclass.Usage{Msg: "no server: give a command after --, or a profile in lspdev.toml"}
		}
		return transport.Stdio(ctx, spec)
	case "tcp":
		opts := transport.ConnectOptions{Timeout: t.ConnectTimeout}
		if len(t.Argv) > 0 {
			opts.Server = &spec
		}
		return transport.TCPConnect(ctx, t.Address, opts)
	case "listen":
		return transport.TCPListen(ctx, spec, transport.ListenOptions{Timeout: t.ConnectTimeout})
	}
	return nil, errclass.Usage{Msg: "unknown transport " + t.Transport}
}

// Close runs shutdown and exit and reports how the server ended. A server
// that exits with a non-zero code after a clean shutdown broke the
// lifecycle, which is a protocol error.
func (s *Session) Close(ctx context.Context) (client.ExitStatus, error) {
	defer s.finish()
	start := time.Now()
	if err := s.Client.Shutdown(ctx); err != nil {
		_ = s.Client.Close(context.WithoutCancel(ctx))
		return client.ExitStatus{}, fmt.Errorf("shutdown: %w", Classify(err, s.Client.Link().Process()))
	}
	s.Timing.Shutdown = time.Since(start)
	start = time.Now()
	st, err := s.Client.Exit(ctx)
	s.Timing.Exit = time.Since(start)
	if err != nil {
		return st, errclass.Protocol{Err: err}
	}
	if st.Known && st.Code != 0 {
		return st, errclass.Protocol{Err: fmt.Errorf("server exited with code %d after shutdown and exit; the spec asks for 0", st.Code)}
	}
	return st, nil
}

// Abort ends the session without the shutdown handshake, after an error.
func (s *Session) Abort(ctx context.Context) {
	_ = s.Client.Close(context.WithoutCancel(ctx))
	s.finish()
}

// FileURI turns a local path into a file:// URI.
func FileURI(path string) string { return document.FileURI(path) }
