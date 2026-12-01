package client

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strconv"

	"github.com/phillarmonic/lspdev/internal/diagstore"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// Diagnostics is the session's diagnostics store. Pushes land in it as
// they arrive; pulls land in it through PullDiagnostics and
// PullWorkspaceDiagnostics.
func (c *Client) Diagnostics() *diagstore.Store { return c.diags }

// SettleDiagnostics waits until the server's diagnostics have settled.
// See diagstore.Store.Settle.
func (c *Client) SettleDiagnostics(ctx context.Context, opts diagstore.SettleOptions) (diagstore.Entry, error) {
	return c.diags.Settle(ctx, opts)
}

func (c *Client) publishDiagnostics(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.PublishDiagnosticsParams](m)
	if err == nil {
		c.diags.Publish(p)
	}
	return protocol.Null{}, err
}

// PullDiagnostics sends textDocument/diagnostic for uri with the last
// result id, records the report, and returns the document's entry. An
// unchanged report keeps the diagnostics the store already holds.
func (c *Client) PullDiagnostics(ctx context.Context, uri string) (diagstore.Entry, error) {
	p := lsp318.DocumentDiagnosticParams{TextDocument: lsp318.TextDocumentIdentifier{URI: protocol.DocumentURI(uri)}}
	if id, ok := c.diags.PreviousResultID(uri); ok {
		p.PreviousResultID = &id
	}
	p.Identifier = c.diagnosticIdentifier()
	var version *int32
	if v, open := c.Version(uri); open {
		version = &v
	}
	token, done := c.collectPartials(func(v jsontext.Value) error {
		var partial lsp318.DocumentDiagnosticReportPartialResult
		if err := json.Unmarshal(v, &partial); err != nil {
			return err
		}
		return c.diags.ApplyPartial(partial)
	})
	p.PartialResultToken = token
	report, err := c.Request[lsp318.DocumentDiagnosticReport](ctx, "textDocument/diagnostic", p)
	if err = errors.Join(err, done()); err != nil {
		return diagstore.Entry{}, err
	}
	if err := c.diags.ApplyDocument(uri, version, report); err != nil {
		return diagstore.Entry{}, err
	}
	e, _ := c.diags.Get(uri)
	return e, nil
}

// PullWorkspaceDiagnostics sends workspace/diagnostic with every stored
// result id and a partial result token, so streamed items land in the
// store as they arrive, and then records the final result.
func (c *Client) PullWorkspaceDiagnostics(ctx context.Context) ([]diagstore.Entry, error) {
	p := lsp318.WorkspaceDiagnosticParams{PreviousResultIds: c.diags.PreviousResultIDs(), Identifier: c.diagnosticIdentifier()}
	token, done := c.collectPartials(func(v jsontext.Value) error {
		var partial lsp318.WorkspaceDiagnosticReportPartialResult
		if err := json.Unmarshal(v, &partial); err != nil {
			return err
		}
		return c.diags.ApplyWorkspace(partial.Items)
	})
	p.PartialResultToken = token
	report, err := c.Request[lsp318.WorkspaceDiagnosticReport](ctx, "workspace/diagnostic", p)
	if err = errors.Join(err, done()); err != nil {
		return nil, err
	}
	if err := c.diags.ApplyWorkspace(report.Items); err != nil {
		return nil, err
	}
	return c.diags.All(), nil
}

// diagnosticIdentifier is the identifier the server registered in its
// diagnostic options, which pulls must echo.
func (c *Client) diagnosticIdentifier() *string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.result == nil {
		return nil
	}
	switch o := c.result.Capabilities.DiagnosticProvider.Value.(type) {
	case lsp318.DiagnosticOptions:
		return o.Identifier
	case lsp318.DiagnosticRegistrationOptions:
		return o.Identifier
	}
	return nil
}

// collectPartials registers a partial result token whose $/progress
// values go to apply, in arrival order on the read loop. done
// unregisters it and returns the first error apply reported.
func (c *Client) collectPartials(apply func(jsontext.Value) error) (lsp318.ProgressToken, func() error) {
	c.mu.Lock()
	c.nextPartial++
	token := "lspdev/partial/" + strconv.FormatUint(c.nextPartial, 10)
	var firstErr error
	c.partials[token] = func(v jsontext.Value) {
		if err := apply(v); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("partial result: %w", err)
		}
	}
	c.mu.Unlock()
	return lsp318.ProgressToken{Value: token}, func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.partials, token)
		return firstErr
	}
}

func (c *Client) partialSink(token string) func(jsontext.Value) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.partials[token]
}
