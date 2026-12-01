package lab

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"maps"
	"slices"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// diagnose reports every undefined name in d.
func diagnose(d *document.Document, a *analysis, enc document.Encoding) []lsp317.Diagnostic {
	out := []lsp317.Diagnostic{}
	for _, t := range a.undefined {
		out = append(out, lsp317.Diagnostic{
			Range:    wireRange(d.Text(), t.start, t.end, enc),
			Severity: new(lsp317.DiagnosticSeverityError),
			Code:     lsp317.DiagnosticCode{Value: diagUndefined},
			Source:   new(languageID),
			Message:  "undefined: " + t.text,
		})
	}
	return out
}

// publish pushes the diagnostics of one document version.
func (s *server) publish(ctx context.Context, d *document.Document) {
	params := lsp317.PublishDiagnosticsParams{
		URI:         protocol.DocumentURI(d.URI),
		Version:     new(d.Version),
		Diagnostics: diagnose(d, analyze(d.Content()), s.encoding()),
	}
	s.faultDiagnostics(d, &params)
	err := s.conn.Notify(ctx, "textDocument/publishDiagnostics", params)
	if err != nil {
		s.logf("publishDiagnostics: %v", err)
	}
}

// resultID names the diagnostics of one document version, so a pull for
// a version the client already has answers "unchanged".
func resultID(d *document.Document) string { return fmt.Sprintf("%s#%d", d.URI, d.Version) }

// pullDiagnostics answers textDocument/diagnostic with a full report, or
// an unchanged one when previousResultId names the current version.
func (s *server) pullDiagnostics(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.DocumentDiagnosticParams](m)
	if err != nil {
		return nil, err
	}
	d, a, err := s.doc(string(p.TextDocument.URI))
	if err != nil {
		return nil, err
	}
	id := resultID(d)
	if p.PreviousResultID != nil && *p.PreviousResultID == id {
		return lsp317.DocumentDiagnosticReport{Value: lsp317.RelatedUnchangedDocumentDiagnosticReport{Kind: "unchanged", ResultID: id}}, nil
	}
	return lsp317.DocumentDiagnosticReport{Value: lsp317.RelatedFullDocumentDiagnosticReport{
		Kind:     "full",
		ResultID: &id,
		Items:    diagnose(d, a, s.encoding()),
	}}, nil
}

// workspaceDiagnostics answers workspace/diagnostic with a report per
// open document. With a partialResultToken it streams one $/progress per
// document and returns an empty final result, as the spec allows.
func (s *server) workspaceDiagnostics(ctx context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.WorkspaceDiagnosticParams](m)
	if err != nil {
		return nil, err
	}
	previous := map[string]string{}
	for _, r := range p.PreviousResultIds {
		previous[string(r.URI)] = r.Value
	}
	s.mu.Lock()
	docs := make([]*document.Document, 0, len(s.docs))
	for _, uri := range slices.Sorted(maps.Keys(s.docs)) {
		docs = append(docs, s.docs[uri].Clone())
	}
	s.mu.Unlock()
	items := make([]lsp317.WorkspaceDocumentDiagnosticReport, len(docs))
	for i, d := range docs {
		id := resultID(d)
		uv := protocol.DocumentURI(d.URI)
		if previous[d.URI] == id {
			items[i] = lsp317.WorkspaceDocumentDiagnosticReport{Value: lsp317.WorkspaceUnchangedDocumentDiagnosticReport{
				Kind: "unchanged", ResultID: id, URI: uv, Version: protocol.Some(d.Version),
			}}
			continue
		}
		items[i] = lsp317.WorkspaceDocumentDiagnosticReport{Value: lsp317.WorkspaceFullDocumentDiagnosticReport{
			Kind: "full", ResultID: &id, URI: uv, Version: protocol.Some(d.Version),
			Items: diagnose(d, analyze(d.Content()), s.encoding()),
		}}
	}
	if p.PartialResultToken.Value == nil {
		return lsp317.WorkspaceDiagnosticReport{Items: items}, nil
	}
	for _, item := range items {
		value, err := json.Marshal(lsp317.WorkspaceDiagnosticReportPartialResult{Items: []lsp317.WorkspaceDocumentDiagnosticReport{item}})
		if err != nil {
			return nil, err
		}
		if err := s.conn.Notify(ctx, "$/progress", lsp317.ProgressParams{Token: p.PartialResultToken, Value: value}); err != nil {
			return nil, err
		}
	}
	return lsp317.WorkspaceDiagnosticReport{Items: []lsp317.WorkspaceDocumentDiagnosticReport{}}, nil
}
