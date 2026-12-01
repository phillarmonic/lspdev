package client

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"os"

	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
	"github.com/phillarmonic/lspdev/internal/workspace"
)

// Start runs initialize and then initialized, leaving the session ready
// for requests.
func (c *Client) Start(ctx context.Context) (*lsp318.InitializeResult, error) {
	res, err := c.Initialize(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.Initialized(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

// Initialize sends initialize and negotiates the position encoding from
// the answer. On an error response the session returns to uninitialized,
// as the spec allows initialize to be retried.
func (c *Client) Initialize(ctx context.Context) (*lsp318.InitializeResult, error) {
	if err := c.advance("initialize"); err != nil {
		return nil, err
	}
	params, err := c.initializeParams()
	if err != nil {
		return nil, err
	}
	m, err := c.call(ctx, "initialize", params)
	if err != nil {
		c.mu.Lock()
		if c.state == StateInitializing {
			c.state = StateUninitialized
		}
		c.mu.Unlock()
		return nil, err
	}
	var res lsp318.InitializeResult
	if err = json.Unmarshal(m.Result, &res); err != nil {
		return nil, errclass.Protocol{Err: fmt.Errorf("decode initialize result: %w", err)}
	}
	enc := document.UTF16
	if pe := res.Capabilities.PositionEncoding; pe != nil {
		var encErr error
		if enc, encErr = document.ParseEncoding(string(*pe)); encErr != nil {
			return nil, errclass.Protocol{Err: fmt.Errorf("initialize result: %w", encErr)}
		}
	}
	c.mu.Lock()
	c.result, c.rawResult, c.encoding = &res, m.Result, enc
	c.ws = workspace.New(enc)
	c.mu.Unlock()
	return &res, nil
}

// initializeParams builds InitializeParams from the generated type and
// splices in the resolved capabilities, which may carry members the
// generated ClientCapabilities type does not know.
func (c *Client) initializeParams() (jsontext.Value, error) {
	cfg := c.cfg
	p := lsp318.InitializeParams{
		// #nosec G115 -- process ids fit in int32 on every supported OS.
		ProcessID:             protocol.Some(int32(os.Getpid())),
		ClientInfo:            &lsp318.ClientInfo{Name: cfg.ClientName},
		RootURI:               protocol.NullOf[protocol.DocumentURI](), //nolint:staticcheck // SA1019: deprecated, yet required in 3.17 InitializeParams
		InitializationOptions: cfg.InitializationOptions,
		Trace:                 &cfg.Trace,
		WorkspaceFolders:      protocol.NullOf[[]lsp318.WorkspaceFolder](),
	}
	if cfg.ClientVersion != "" {
		p.ClientInfo.Version = &cfg.ClientVersion
	}
	if cfg.RootURI != "" {
		p.RootURI = protocol.Some(protocol.DocumentURI(cfg.RootURI)) //nolint:staticcheck // SA1019: servers that predate workspaceFolders still read it
	}
	if cfg.WorkspaceFolders != nil {
		p.WorkspaceFolders = protocol.Some(cfg.WorkspaceFolders)
	}
	base, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("encode initialize params: %w", err)
	}
	// The generated type encodes empty capabilities as {}; merging the
	// resolved object into it keeps every member, known or not.
	patch := jsontext.Value(`{"capabilities":` + string(c.caps) + `}`)
	return clientprofile.Merge(base, patch)
}

// Initialized sends the initialized notification.
func (c *Client) Initialized(ctx context.Context) error {
	if err := c.advance("initialized"); err != nil {
		return err
	}
	return c.notify(ctx, "initialized", lsp318.InitializedParams{})
}

// InitializeResult is the server's answer to initialize, or nil before it.
func (c *Client) InitializeResult() *lsp318.InitializeResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.result
}

// RawInitializeResult is the initialize result exactly as the server sent
// it, for shape validation.
func (c *Client) RawInitializeResult() jsontext.Value {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rawResult
}

// SetTrace sends $/setTrace.
func (c *Client) SetTrace(ctx context.Context, v lsp318.TraceValue) error {
	if err := c.require("set trace", StateInitialized); err != nil {
		return err
	}
	return c.notify(ctx, "$/setTrace", lsp318.SetTraceParams{Value: v})
}

// Shutdown sends the shutdown request. Only exit may follow.
func (c *Client) Shutdown(ctx context.Context) error {
	if err := c.advance("shutdown"); err != nil {
		return err
	}
	_, err := c.call(ctx, "shutdown", nil)
	return err
}

// ExitStatus is how the server ended after exit.
type ExitStatus struct {
	// Code is the process exit code; -1 when it was killed by a signal.
	Code int `json:"code"`
	// Known is false when lspdev did not launch the server, as with a TCP
	// connection to a server someone else runs.
	Known bool `json:"known"`
	// Forced is true when the server did not exit in time and was killed.
	Forced bool `json:"forced"`
}

// Exit sends exit, waits for the server to end until ctx is done, then
// closes the session and records the exit status. The spec allows exit
// from any state; a server that did not see shutdown should exit with 1.
func (c *Client) Exit(ctx context.Context) (ExitStatus, error) {
	if err := c.advance("exit"); err != nil {
		return ExitStatus{}, err
	}
	sendErr := c.notify(ctx, "exit", nil)
	proc := c.link.Process()
	if proc != nil {
		select {
		case <-proc.Done():
		case <-ctx.Done():
		}
	}
	closeErr := c.Close(ctx)
	st := ExitStatus{}
	if proc != nil {
		st = ExitStatus{Code: proc.ExitCode(), Known: true, Forced: proc.Forced()}
	}
	c.mu.Lock()
	c.exit = &st
	c.mu.Unlock()
	if sendErr != nil {
		return st, fmt.Errorf("send exit: %w", sendErr)
	}
	if st.Forced {
		return st, fmt.Errorf("server did not exit after the exit notification: %w", ctx.Err())
	}
	// A non-zero exit code is a finding for the caller, not an error here;
	// closeErr reports it, so drop it when the code is known.
	if st.Known {
		return st, nil
	}
	return st, closeErr
}

// ExitStatus reports the server's exit status once Exit has returned.
func (c *Client) ExitStatus() (ExitStatus, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.exit == nil {
		return ExitStatus{}, false
	}
	return *c.exit, true
}
