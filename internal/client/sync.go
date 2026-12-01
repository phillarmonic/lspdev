package client

import (
	"context"
	"fmt"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// DidOpen opens a document at version 1 and sends didOpen.
func (c *Client) DidOpen(ctx context.Context, uri, languageID, text string) error {
	if err := c.require("open "+uri, StateInitialized); err != nil {
		return err
	}
	c.mu.Lock()
	if _, open := c.ws.Version(uri); open {
		c.mu.Unlock()
		return fmt.Errorf("client: %s is already open", uri)
	}
	c.ws.Open(uri, languageID, 1, text)
	c.langs[uri] = languageID
	c.mu.Unlock()
	return c.notify(ctx, "textDocument/didOpen", lsp318.DidOpenTextDocumentParams{TextDocument: lsp318.TextDocumentItem{
		URI: protocol.DocumentURI(uri), LanguageID: lsp318.LanguageKind(languageID), Version: 1, Text: text,
	}})
}

// DidChange applies changes to an open document, moves it to the next
// version, and sends didChange with the same changes. Ranges are in the
// negotiated encoding; a change without a range replaces the document.
func (c *Client) DidChange(ctx context.Context, uri string, changes ...document.Change) error {
	if err := c.require("change "+uri, StateInitialized); err != nil {
		return err
	}
	version, err := c.edit(uri, changes)
	if err != nil {
		return err
	}
	return c.sendChange(ctx, uri, version, changes)
}

// edit applies changes to the workspace copy and returns the new version.
func (c *Client) edit(uri string, changes []document.Change) (int32, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	version, open := c.ws.Version(uri)
	if !open {
		return 0, fmt.Errorf("client: %s is not open", uri)
	}
	content, _ := c.ws.Content(uri)
	d := document.New(uri, c.langs[uri], version, content, c.encoding)
	if err := d.ApplyChanges(version+1, changes); err != nil {
		return 0, fmt.Errorf("client: change %s: %w", uri, err)
	}
	c.ws.Open(uri, c.langs[uri], version+1, d.Content())
	return version + 1, nil
}

func (c *Client) sendChange(ctx context.Context, uri string, version int32, changes []document.Change) error {
	events := make([]lsp318.TextDocumentContentChangeEvent, len(changes))
	for i, ch := range changes {
		if ch.Range == nil {
			events[i] = lsp318.TextDocumentContentChangeEvent{Value: lsp318.TextDocumentContentChangeWholeDocument{Text: ch.Text}}
			continue
		}
		events[i] = lsp318.TextDocumentContentChangeEvent{Value: lsp318.TextDocumentContentChangePartial{Range: wireRange(*ch.Range), Text: ch.Text}}
	}
	return c.notify(ctx, "textDocument/didChange", lsp318.DidChangeTextDocumentParams{
		TextDocument:   lsp318.VersionedTextDocumentIdentifier{URI: protocol.DocumentURI(uri), Version: version},
		ContentChanges: events,
	})
}

// DidSave sends didSave, with the text when includeText is set.
func (c *Client) DidSave(ctx context.Context, uri string, includeText bool) error {
	if err := c.require("save "+uri, StateInitialized); err != nil {
		return err
	}
	c.mu.Lock()
	content, ok := c.ws.Content(uri)
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("client: %s is not in the workspace", uri)
	}
	p := lsp318.DidSaveTextDocumentParams{TextDocument: lsp318.TextDocumentIdentifier{URI: protocol.DocumentURI(uri)}}
	if includeText {
		p.Text = &content
	}
	return c.notify(ctx, "textDocument/didSave", p)
}

// DidClose closes a document and sends didClose. Its content stays in the
// workspace, no longer open.
func (c *Client) DidClose(ctx context.Context, uri string) error {
	if err := c.require("close "+uri, StateInitialized); err != nil {
		return err
	}
	c.mu.Lock()
	if _, open := c.ws.Version(uri); !open {
		c.mu.Unlock()
		return fmt.Errorf("client: %s is not open", uri)
	}
	content, _ := c.ws.Content(uri)
	c.ws.Put(uri, content)
	delete(c.langs, uri)
	c.mu.Unlock()
	return c.notify(ctx, "textDocument/didClose", lsp318.DidCloseTextDocumentParams{TextDocument: lsp318.TextDocumentIdentifier{URI: protocol.DocumentURI(uri)}})
}

// Content returns a document's current text in the client's workspace.
func (c *Client) Content(uri string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ws.Content(uri)
}

// Version returns an open document's current version.
func (c *Client) Version(uri string) (int32, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ws.Version(uri)
}

func wireRange(r document.Range) lsp318.Range {
	return lsp318.Range{
		Start: lsp318.Position{Line: r.Start.Line, Character: r.Start.Character},
		End:   lsp318.Position{Line: r.End.Line, Character: r.End.Character},
	}
}

// Seed adds a file the client knows without opening it, as an editor
// knows the files on disk that an edit may touch. A file the client
// already holds keeps its content.
func (c *Client) Seed(uri, content string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.ws.Content(uri); !ok {
		c.ws.Put(uri, content)
	}
}

// Files returns every file the client's workspace holds, open or not,
// keyed by URI.
func (c *Client) Files() map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ws.Snapshot()
}
