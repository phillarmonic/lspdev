package lab

import (
	"context"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

func (s *server) didOpen(ctx context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.DidOpenTextDocumentParams](m)
	if err != nil {
		s.logf("didOpen: %v", err)
		return null, nil
	}
	td := p.TextDocument
	uri := string(td.URI)
	d := document.New(uri, td.LanguageID, td.Version, td.Text, s.encoding())
	s.mu.Lock()
	s.docs[uri] = d
	snap := d.Clone()
	s.mu.Unlock()
	s.publish(ctx, snap)
	return null, nil
}

func (s *server) didChange(ctx context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.DidChangeTextDocumentParams](m)
	if err != nil {
		s.logf("didChange: %v", err)
		return null, nil
	}
	changes := make([]document.Change, 0, len(p.ContentChanges))
	for _, c := range p.ContentChanges {
		switch v := c.Value.(type) {
		case lsp317.TextDocumentContentChangeEventLiteral1:
			r := docRange(v.Range)
			changes = append(changes, document.Change{Range: &r, Text: v.Text})
		case lsp317.TextDocumentContentChangeEventLiteral2:
			changes = append(changes, document.Change{Text: v.Text})
		}
	}
	uri := string(p.TextDocument.URI)
	s.mu.Lock()
	d, ok := s.docs[uri]
	var snap *document.Document
	if ok {
		if err := d.ApplyChanges(p.TextDocument.Version, changes); err != nil {
			s.logf("didChange %s: %v", uri, err)
		}
		snap = d.Clone()
	}
	s.mu.Unlock()
	if !ok {
		s.logf("didChange for a document that is not open: %s", uri)
		return null, nil
	}
	s.publish(ctx, snap)
	return null, nil
}

func (s *server) didClose(ctx context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.DidCloseTextDocumentParams](m)
	if err != nil {
		s.logf("didClose: %v", err)
		return null, nil
	}
	uri := string(p.TextDocument.URI)
	s.mu.Lock()
	delete(s.docs, uri)
	s.mu.Unlock()
	// Clear the diagnostics of a closed document, as clients expect.
	if err := s.conn.Notify(ctx, "textDocument/publishDiagnostics", lsp317.PublishDiagnosticsParams{
		URI:         p.TextDocument.URI,
		Diagnostics: s.closedDiagnostics(),
	}); err != nil {
		s.logf("publishDiagnostics: %v", err)
	}
	return null, nil
}
