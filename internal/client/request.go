package client

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"runtime/pprof"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// Request sends method once the session is initialized and decodes the
// result into R, typically a generated result type such as
// lsp318.TextDocumentHoverResult. A response error comes back as
// *jsonrpc.ResponseError. A result that does not decode into R is an
// errclass.Protocol error: the server broke the method's result shape.
func (c *Client) Request[R any](ctx context.Context, method string, params any) (R, error) {
	var zero R
	if err := c.require(method, StateInitialized); err != nil {
		return zero, err
	}
	m, err := c.call(ctx, method, params)
	if err != nil {
		return zero, err
	}
	var r R
	if err := json.Unmarshal(m.Result, &r); err != nil {
		return zero, errclass.Protocol{Err: fmt.Errorf("decode %s result: %w", method, err)}
	}
	return r, nil
}

// Notify sends a notification once the session is initialized.
func (c *Client) Notify(ctx context.Context, method string, params any) error {
	if err := c.require(method, StateInitialized); err != nil {
		return err
	}
	return c.notify(ctx, method, params)
}

// call sends a request under a pprof label naming the method.
func (c *Client) call(ctx context.Context, method string, params any) (m *jsonrpc.Message, err error) {
	pprof.Do(ctx, labels(method, "client-to-server"), func(ctx context.Context) {
		m, err = c.conn.Call(ctx, method, params)
	})
	return m, err
}

func (c *Client) notify(ctx context.Context, method string, params any) (err error) {
	pprof.Do(ctx, labels(method, "client-to-server"), func(ctx context.Context) {
		err = c.conn.Notify(ctx, method, params)
	})
	return err
}

// labels are the pprof labels for one LSP message. Both values come from
// small fixed sets, so profiles stay readable.
func labels(method, direction string) pprof.LabelSet {
	return pprof.Labels("lsp.method", method, "lsp.direction", direction)
}
