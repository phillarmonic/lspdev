package diagstore

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// UnchangedError reports an "unchanged" pull result for a document whose
// stored result id differs, or that the store has never seen. The server
// claimed the client already holds a result it does not hold.
type UnchangedError struct {
	URI string
	// Have is the stored result id, empty when there is none.
	Have, Got string
}

func (e *UnchangedError) Error() string {
	if e.Have == "" {
		return fmt.Sprintf("diagnostics for %s reported unchanged (result %q), but no earlier result was stored", e.URI, e.Got)
	}
	return fmt.Sprintf("diagnostics for %s reported unchanged as result %q, but the stored result is %q", e.URI, e.Got, e.Have)
}

// PreviousResultID returns the result id to send as previousResultId when
// pulling uri, if the last pull gave one.
func (s *Store) PreviousResultID(uri string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[uri]
	if !ok || e.ResultID == "" {
		return "", false
	}
	return e.ResultID, true
}

// PreviousResultIDs lists the result ids to send with workspace/diagnostic,
// sorted by URI.
func (s *Store) PreviousResultIDs() []lsp318.PreviousResultId {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []lsp318.PreviousResultId{}
	for _, uri := range slices.Sorted(maps.Keys(s.entries)) {
		if id := s.entries[uri].ResultID; id != "" {
			out = append(out, lsp318.PreviousResultId{URI: protocol.DocumentURI(uri), Value: id})
		}
	}
	return out
}

// ApplyDocument records a textDocument/diagnostic report for uri, pulled
// while the document was at version (nil when it was not open). A full
// report replaces the diagnostics; an unchanged report keeps them and
// only confirms them. Related documents in a full report are applied too.
// On error nothing is recorded.
func (s *Store) ApplyDocument(uri string, version *int32, report lsp318.DocumentDiagnosticReport) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch r := report.Value.(type) {
	case lsp318.RelatedFullDocumentDiagnosticReport:
		related, err := s.checkRelatedLocked(r.RelatedDocuments)
		if err != nil {
			return err
		}
		s.fullLocked(uri, version, Pull, r.ResultID, r.Items)
		related()
	case lsp318.RelatedUnchangedDocumentDiagnosticReport:
		if err := s.checkUnchangedLocked(uri, r.ResultID); err != nil {
			return err
		}
		s.unchangedLocked(uri, version, Pull)
	default:
		return fmt.Errorf("diagnostics for %s: report holds no full or unchanged value", uri)
	}
	return nil
}

// ApplyPartial records a textDocument/diagnostic partial result, which
// carries only related documents.
func (s *Store) ApplyPartial(p lsp318.DocumentDiagnosticReportPartialResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	related := make(map[protocol.DocumentURI]lsp318.RelatedFullDocumentDiagnosticReportRelatedDocumentsValue, len(p.RelatedDocuments))
	for uri, v := range p.RelatedDocuments {
		related[uri] = lsp318.RelatedFullDocumentDiagnosticReportRelatedDocumentsValue(v)
	}
	apply, err := s.checkRelatedLocked(related)
	if err != nil {
		return err
	}
	apply()
	return nil
}

// ApplyWorkspace records the items of a workspace/diagnostic result or
// partial result. Each item names its own document and version. A bad
// item fails the whole call and nothing is recorded.
func (s *Store) ApplyWorkspace(items []lsp318.WorkspaceDocumentDiagnosticReport) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range items {
		switch r := item.Value.(type) {
		case lsp318.WorkspaceFullDocumentDiagnosticReport:
		case lsp318.WorkspaceUnchangedDocumentDiagnosticReport:
			if err := s.checkUnchangedLocked(string(r.URI), r.ResultID); err != nil {
				return err
			}
		default:
			return errors.New("workspace diagnostics: item holds no full or unchanged value")
		}
	}
	for _, item := range items {
		switch r := item.Value.(type) {
		case lsp318.WorkspaceFullDocumentDiagnosticReport:
			s.fullLocked(string(r.URI), version(r.Version), Workspace, r.ResultID, r.Items)
		case lsp318.WorkspaceUnchangedDocumentDiagnosticReport:
			s.unchangedLocked(string(r.URI), version(r.Version), Workspace)
		}
	}
	return nil
}

// checkRelatedLocked validates related documents and returns the function
// that applies them, so a report is recorded whole or not at all.
func (s *Store) checkRelatedLocked(related map[protocol.DocumentURI]lsp318.RelatedFullDocumentDiagnosticReportRelatedDocumentsValue) (func(), error) {
	uris := slices.Sorted(maps.Keys(related))
	for _, uri := range uris {
		switch r := related[uri].Value.(type) {
		case lsp318.FullDocumentDiagnosticReport:
		case lsp318.UnchangedDocumentDiagnosticReport:
			if err := s.checkUnchangedLocked(string(uri), r.ResultID); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("related diagnostics for %s: report holds no full or unchanged value", uri)
		}
	}
	return func() {
		for _, uri := range uris {
			switch r := related[uri].Value.(type) {
			case lsp318.FullDocumentDiagnosticReport:
				s.fullLocked(string(uri), nil, Pull, r.ResultID, r.Items)
			case lsp318.UnchangedDocumentDiagnosticReport:
				s.unchangedLocked(string(uri), nil, Pull)
			}
		}
	}, nil
}

func (s *Store) checkUnchangedLocked(uri, got string) error {
	have := ""
	if e, ok := s.entries[uri]; ok {
		have = e.ResultID
	}
	if have != got {
		return &UnchangedError{URI: uri, Have: have, Got: got}
	}
	return nil
}

func (s *Store) fullLocked(uri string, version *int32, src Source, resultID *string, items []lsp318.Diagnostic) {
	e := s.entryLocked(uri)
	e.Diagnostics = nonNil(items)
	e.Version, e.Source = version, src
	e.ResultID = ""
	if resultID != nil {
		e.ResultID = *resultID
	}
	e.Reports++
	e.Updated = time.Now()
	s.touchLocked()
}

// unchangedLocked confirms the stored diagnostics. It does not count as a
// change for settling: nothing the server reports has moved.
func (s *Store) unchangedLocked(uri string, version *int32, src Source) {
	e := s.entries[uri]
	if version != nil {
		e.Version = version
	}
	e.Source = src
	e.Reports++
	e.Unchanged++
	e.Updated = time.Now()
}

func version(v protocol.Nullable[int32]) *int32 {
	if n, ok := v.Get(); ok {
		return &n
	}
	return nil
}
