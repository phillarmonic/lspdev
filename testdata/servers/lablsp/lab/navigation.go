package lab

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"maps"
	"slices"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// identAtParams resolves the identifier under a TextDocumentPositionParams.
func (s *server) identAtParams(uri lsp317.TextDocumentIdentifier, pos lsp317.Position) (*document.Document, *analysis, token, bool, error) {
	d, a, err := s.doc(string(uri.URI))
	if err != nil {
		return nil, nil, token{}, false, err
	}
	off, ok := offsetAt(d, pos, s.encoding())
	if !ok {
		return d, a, token{}, false, nil
	}
	t, ok := a.identAt(off)
	return d, a, t, ok, nil
}

func (s *server) hover(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.HoverParams](m)
	if err != nil {
		return nil, err
	}
	d, a, tok, ok, err := s.identAtParams(p.TextDocument, p.Position)
	if err != nil || !ok {
		return nil, err
	}
	enc := s.encoding()
	if s.faults.on(faultHoverByteColumns) {
		enc = document.UTF8
	}
	r := wireRange(d.Text(), tok.start, tok.end, enc)
	if s.faults.on(faultHoverMissingContents) {
		b, err := json.Marshal(map[string]lsp317.Range{"range": r})
		return jsontext.Value(b), err
	}
	text := "undefined: " + tok.text
	if def, ok := a.defs[tok.text]; ok {
		text = "let " + def.name + " = " + def.expr
	}
	content := lsp317.MarkupContent{Kind: lsp317.MarkupKindPlainText, Value: text}
	if s.markdownHover() {
		content = lsp317.MarkupContent{Kind: lsp317.MarkupKindMarkdown, Value: "```lab\n" + text + "\n```"}
	}
	return lsp317.Hover{Contents: lsp317.HoverContents{Value: content}, Range: &r}, nil
}

func (s *server) definition(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.DefinitionParams](m)
	if err != nil {
		return nil, err
	}
	d, a, tok, ok, err := s.identAtParams(p.TextDocument, p.Position)
	if err != nil || !ok {
		return nil, err
	}
	def, ok := a.defs[tok.text]
	if !ok {
		return null, nil
	}
	loc := lsp317.Location{URI: p.TextDocument.URI, Range: wireRange(d.Text(), def.nameStart, def.nameEnd, s.encoding())}
	return lsp317.TextDocumentDefinitionResult{Value: lsp317.Definition{Value: loc}}, nil
}

func (s *server) references(ctx context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.ReferenceParams](m)
	if err != nil {
		return nil, err
	}
	d, a, tok, ok, err := s.identAtParams(p.TextDocument, p.Position)
	if err != nil || !ok {
		return nil, err
	}
	locs := []lsp317.Location{}
	for _, t := range a.occurrences(tok.text, p.Context.IncludeDeclaration) {
		locs = append(locs, lsp317.Location{URI: p.TextDocument.URI, Range: wireRange(d.Text(), t.start, t.end, s.encoding())})
	}
	if p.PartialResultToken.Value == nil || len(locs) < 2 {
		return locs, nil
	}
	// With a partial result token, every location but the last streams
	// as its own partial result, and the response carries the last.
	for _, loc := range locs[:len(locs)-1] {
		value, err := json.Marshal([]lsp317.Location{loc})
		if err != nil {
			return nil, err
		}
		if err := s.conn.Notify(ctx, "$/progress", lsp317.ProgressParams{Token: p.PartialResultToken, Value: value}); err != nil {
			return nil, err
		}
	}
	return locs[len(locs)-1:], nil
}

func (s *server) documentSymbol(ctx context.Context, m *jsonrpc.Message) (any, error) {
	if err := s.documentSymbolFault(ctx, m); err != nil {
		return nil, err
	}
	p, err := decode[lsp317.DocumentSymbolParams](m)
	if err != nil {
		return nil, err
	}
	d, a, err := s.doc(string(p.TextDocument.URI))
	if err != nil {
		return nil, err
	}
	enc := s.encoding()
	syms := []lsp317.DocumentSymbol{}
	for _, name := range a.order {
		def := a.defs[name]
		syms = append(syms, lsp317.DocumentSymbol{
			Name:           def.name,
			Detail:         new(def.expr),
			Kind:           lsp317.SymbolKindVariable,
			Range:          wireRange(d.Text(), def.lineStart, def.lineEnd, enc),
			SelectionRange: wireRange(d.Text(), def.nameStart, def.nameEnd, enc),
		})
	}
	return lsp317.TextDocumentDocumentSymbolResult{Value: syms}, nil
}

func (s *server) rename(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.RenameParams](m)
	if err != nil {
		return nil, err
	}
	if !validIdent(p.NewName) {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeRequestFailed, Message: p.NewName + " is not a valid lab identifier"}
	}
	_, _, tok, ok, err := s.identAtParams(p.TextDocument, p.Position)
	if err != nil || !ok {
		return nil, err
	}
	// Lab files share one namespace, so a rename reaches every open
	// document that uses the name.
	var changes []docEdits
	for _, uri := range s.openURIs() {
		d, a, err := s.doc(uri)
		if err != nil {
			return nil, err
		}
		var edits []lsp317.TextEdit
		for _, t := range a.occurrences(tok.text, true) {
			edits = append(edits, lsp317.TextEdit{Range: wireRange(d.Text(), t.start, t.end, s.encoding()), NewText: p.NewName})
		}
		if len(edits) > 0 {
			changes = append(changes, docEdits{d, edits})
		}
	}
	return s.workspaceEdits(changes), nil
}

// docEdits are the edits to one document.
type docEdits struct {
	doc   *document.Document
	edits []lsp317.TextEdit
}

// openURIs lists the open documents, sorted.
func (s *server) openURIs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(maps.Keys(s.docs))
}

// workspaceEdits builds one edit over several documents, versioned when
// the client supports documentChanges.
func (s *server) workspaceEdits(changes []docEdits) lsp317.WorkspaceEdit {
	if !s.versionedEdits() {
		out := lsp317.WorkspaceEdit{Changes: map[protocol.DocumentURI][]lsp317.TextEdit{}}
		for _, c := range changes {
			out.Changes[protocol.DocumentURI(c.doc.URI)] = c.edits
		}
		return out
	}
	var dc []lsp317.WorkspaceEditDocumentChanges
	for _, c := range changes {
		dc = append(dc, lsp317.WorkspaceEditDocumentChanges{Value: versioned(c.doc, c.edits)})
	}
	return lsp317.WorkspaceEdit{DocumentChanges: dc}
}

// versioned is a TextDocumentEdit for d at its current version.
func versioned(d *document.Document, edits []lsp317.TextEdit) lsp317.TextDocumentEdit {
	wrapped := make([]lsp317.TextDocumentEditEdits, len(edits))
	for i, e := range edits {
		wrapped[i] = lsp317.TextDocumentEditEdits{Value: e}
	}
	return lsp317.TextDocumentEdit{
		TextDocument: lsp317.OptionalVersionedTextDocumentIdentifier{URI: protocol.DocumentURI(d.URI), Version: protocol.Some(d.Version)},
		Edits:        wrapped,
	}
}

// workspaceEdit wraps edits to one document, versioned when the client
// accepts documentChanges.
func (s *server) workspaceEdit(d *document.Document, edits []lsp317.TextEdit) lsp317.WorkspaceEdit {
	return s.workspaceEdits([]docEdits{{d, edits}})
}
