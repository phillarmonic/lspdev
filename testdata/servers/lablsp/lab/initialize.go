package lab

import (
	"context"
	"encoding/json/jsontext"
	"slices"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// commandDefineAll defines every undefined name through workspace/applyEdit.
const commandDefineAll = "lab.defineAll"

// Semantic token legend. Indexes are the token type numbers on the wire.
var (
	tokenTypes     = []string{"variable", "keyword", "number", "comment"}
	tokenModifiers = []string{"declaration"}
)

func (s *server) initialize(ctx context.Context, m *jsonrpc.Message) (any, error) {
	params, err := decode[lsp317.InitializeParams](m)
	if err != nil {
		return nil, err
	}
	if s.faults.on(faultNotifyDuringInitialize) {
		_ = s.conn.Notify(ctx, "textDocument/publishDiagnostics", lsp317.PublishDiagnosticsParams{URI: "file:///lab/early.lab", Diagnostics: []lsp317.Diagnostic{}})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inited {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidRequest, Message: "initialize sent twice"}
	}
	s.inited = true
	s.caps = params.Capabilities
	s.enc = negotiateEncoding(params.Capabilities)
	if enc, forced := s.unofferedEncoding(); forced {
		s.enc = enc
	}
	if s.faults.on(faultMalformedInitializeResult) {
		return jsontext.Value(`{"capabilities":"none","serverInfo":{"name":"lablsp"}}`), nil
	}
	enc := lsp317.PositionEncodingKind(s.enc)
	caps := serverCapabilities(enc)
	s.interfaceFaults(&caps)
	return lsp317.InitializeResult{
		ServerInfo:   &lsp317.InitializeResultServerInfo{Name: "lablsp", Version: new("0.1.0")},
		Capabilities: caps,
	}, nil
}

// negotiateEncoding picks the client's first offered encoding, or UTF-16
// when it offers none, which every client must support.
func negotiateEncoding(caps lsp317.ClientCapabilities) document.Encoding {
	if caps.General == nil {
		return document.UTF16
	}
	for _, k := range caps.General.PositionEncodings {
		if enc, err := document.ParseEncoding(string(k)); err == nil {
			return enc
		}
	}
	return document.UTF16
}

func serverCapabilities(enc lsp317.PositionEncodingKind) lsp317.ServerCapabilities {
	return lsp317.ServerCapabilities{
		PositionEncoding: &enc,
		TextDocumentSync: lsp317.ServerCapabilitiesTextDocumentSync{Value: lsp317.TextDocumentSyncOptions{
			OpenClose: new(true),
			Change:    new(lsp317.TextDocumentSyncKindIncremental),
		}},
		HoverProvider:          lsp317.ServerCapabilitiesHoverProvider{Value: true},
		CompletionProvider:     &lsp317.CompletionOptions{ResolveProvider: new(true)},
		DefinitionProvider:     lsp317.ServerCapabilitiesDefinitionProvider{Value: true},
		ReferencesProvider:     lsp317.ServerCapabilitiesReferencesProvider{Value: true},
		DocumentSymbolProvider: lsp317.ServerCapabilitiesDocumentSymbolProvider{Value: true},
		RenameProvider:         lsp317.ServerCapabilitiesRenameProvider{Value: true},
		CodeActionProvider: lsp317.ServerCapabilitiesCodeActionProvider{Value: lsp317.CodeActionOptions{
			CodeActionKinds: []lsp317.CodeActionKind{lsp317.CodeActionKindQuickFix, lsp317.CodeActionKindSourceFixAll, lsp317.CodeActionKindRefactorExtract},
			ResolveProvider: new(true),
		}},
		DocumentFormattingProvider: lsp317.ServerCapabilitiesDocumentFormattingProvider{Value: true},
		FoldingRangeProvider:       lsp317.ServerCapabilitiesFoldingRangeProvider{Value: true},
		SemanticTokensProvider: lsp317.ServerCapabilitiesSemanticTokensProvider{Value: lsp317.SemanticTokensOptions{
			Legend: lsp317.SemanticTokensLegend{TokenTypes: tokenTypes, TokenModifiers: tokenModifiers},
			Full:   lsp317.SemanticTokensOptionsFull{Value: true},
		}},
		DiagnosticProvider: lsp317.ServerCapabilitiesDiagnosticProvider{Value: lsp317.DiagnosticOptions{
			Identifier:           new(languageID),
			WorkspaceDiagnostics: true,
		}},
		ExecuteCommandProvider: &lsp317.ExecuteCommandOptions{Commands: []string{commandDefineAll}},
	}
}

// Client capability queries.

func (s *server) markdownHover() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	td := s.caps.TextDocument
	return td != nil && td.Hover != nil && slices.Contains(td.Hover.ContentFormat, lsp317.MarkupKindMarkdown)
}

// canCreateFiles reports whether the client applies versioned edits with
// a create operation.
func (s *server) canCreateFiles() bool {
	if !s.versionedEdits() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.caps.Workspace.WorkspaceEdit.ResourceOperations, lsp317.ResourceOperationKindCreate)
}

func (s *server) versionedEdits() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ws := s.caps.Workspace
	return ws != nil && ws.WorkspaceEdit != nil && ws.WorkspaceEdit.DocumentChanges != nil && *ws.WorkspaceEdit.DocumentChanges
}

func (s *server) canApplyEdit() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ws := s.caps.Workspace
	return ws != nil && ws.ApplyEdit != nil && *ws.ApplyEdit
}

// lazyCodeActionEdit reports whether the client resolves a code action's
// edit later through codeAction/resolve.
func (s *server) lazyCodeActionEdit() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	td := s.caps.TextDocument
	if td == nil || td.CodeAction == nil || td.CodeAction.ResolveSupport == nil {
		return false
	}
	return slices.Contains(td.CodeAction.ResolveSupport.Properties, "edit")
}

func (s *server) encoding() document.Encoding {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enc
}
