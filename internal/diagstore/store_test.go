package diagstore_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/phillarmonic/lspdev/internal/diagstore"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

const uri = "file:///w/a.lab"

func diag(msg string) lsp318.Diagnostic {
	return lsp318.Diagnostic{Message: lsp318.DiagnosticMessage{Value: msg}}
}

// text returns a diagnostic's message when it is plain text.
func text(d lsp318.Diagnostic) string { s, _ := d.Message.Value.(string); return s }

func publish(s *diagstore.Store, version int32, msgs ...string) {
	d := []lsp318.Diagnostic{}
	for _, m := range msgs {
		d = append(d, diag(m))
	}
	s.Publish(lsp318.PublishDiagnosticsParams{URI: uri, Version: &version, Diagnostics: d})
}

func full(id string, msgs ...string) lsp318.DocumentDiagnosticReport {
	d := []lsp318.Diagnostic{}
	for _, m := range msgs {
		d = append(d, diag(m))
	}
	return lsp318.DocumentDiagnosticReport{Value: lsp318.RelatedFullDocumentDiagnosticReport{Kind: "full", ResultID: &id, Items: d}}
}

func unchanged(id string) lsp318.DocumentDiagnosticReport {
	return lsp318.DocumentDiagnosticReport{Value: lsp318.RelatedUnchangedDocumentDiagnosticReport{Kind: "unchanged", ResultID: id}}
}

func TestPublishReplacesAndClears(t *testing.T) {
	s := diagstore.New()
	publish(s, 1, "a", "b")
	publish(s, 2, "c")
	e, _ := s.Get(uri)
	if len(e.Diagnostics) != 1 || *e.Version != 2 || e.Reports != 2 || e.Source != diagstore.Push {
		t.Fatalf("entry = %+v", e)
	}
	s.Publish(lsp318.PublishDiagnosticsParams{URI: uri})
	e, _ = s.Get(uri)
	if e.Diagnostics == nil || len(e.Diagnostics) != 0 || e.Version != nil {
		t.Fatalf("cleared entry = %+v", e)
	}
}

func TestUnchangedPullKeepsPreviousDiagnostics(t *testing.T) {
	s := diagstore.New()
	v1, v2 := int32(1), int32(2)
	if err := s.ApplyDocument(uri, &v1, full("r1", "undefined: z")); err != nil {
		t.Fatal(err)
	}
	if id, ok := s.PreviousResultID(uri); !ok || id != "r1" {
		t.Fatalf("previous result id = %q, %v", id, ok)
	}
	if err := s.ApplyDocument(uri, &v2, unchanged("r1")); err != nil {
		t.Fatal(err)
	}
	e, _ := s.Get(uri)
	if len(e.Diagnostics) != 1 || text(e.Diagnostics[0]) != "undefined: z" {
		t.Fatalf("unchanged dropped the diagnostics: %+v", e)
	}
	if e.ResultID != "r1" || e.Unchanged != 1 || e.Reports != 2 || *e.Version != 2 {
		t.Fatalf("entry = %+v", e)
	}
}

func TestUnchangedWithoutAMatchingResultFails(t *testing.T) {
	s := diagstore.New()
	err := s.ApplyDocument(uri, nil, unchanged("r9"))
	if ue, ok := errors.AsType[*diagstore.UnchangedError](err); !ok || ue.Have != "" {
		t.Fatalf("err = %v", err)
	}
	if err = s.ApplyDocument(uri, nil, full("r1")); err != nil {
		t.Fatal(err)
	}
	err = s.ApplyDocument(uri, nil, unchanged("r2"))
	if ue, ok := errors.AsType[*diagstore.UnchangedError](err); !ok || ue.Have != "r1" || ue.Got != "r2" {
		t.Fatalf("err = %v", err)
	}
}

func TestRelatedDocumentsApplyWithTheReport(t *testing.T) {
	s := diagstore.New()
	other := protocol.DocumentURI("file:///w/b.lab")
	id := "rb"
	report := lsp318.DocumentDiagnosticReport{Value: lsp318.RelatedFullDocumentDiagnosticReport{
		Kind: "full", Items: []lsp318.Diagnostic{diag("here")},
		RelatedDocuments: map[protocol.DocumentURI]lsp318.RelatedFullDocumentDiagnosticReportRelatedDocumentsValue{
			other: {Value: lsp318.FullDocumentDiagnosticReport{Kind: "full", ResultID: &id, Items: []lsp318.Diagnostic{diag("there")}}},
		},
	}}
	if err := s.ApplyDocument(uri, nil, report); err != nil {
		t.Fatal(err)
	}
	if all := s.All(); len(all) != 2 || text(all[1].Diagnostics[0]) != "there" || all[1].ResultID != "rb" {
		t.Fatalf("entries = %+v", all)
	}
	bad := lsp318.DocumentDiagnosticReport{Value: lsp318.RelatedFullDocumentDiagnosticReport{
		Kind: "full", Items: []lsp318.Diagnostic{},
		RelatedDocuments: map[protocol.DocumentURI]lsp318.RelatedFullDocumentDiagnosticReportRelatedDocumentsValue{
			other: {Value: lsp318.UnchangedDocumentDiagnosticReport{Kind: "unchanged", ResultID: "stale"}},
		},
	}}
	if err := s.ApplyDocument(uri, nil, bad); err == nil {
		t.Fatal("a stale related result was accepted")
	}
	if e, _ := s.Get(uri); len(e.Diagnostics) != 1 {
		t.Fatalf("a refused report changed the document: %+v", e)
	}
}

func TestWorkspaceItems(t *testing.T) {
	s := diagstore.New()
	id := "w1"
	first := []lsp318.WorkspaceDocumentDiagnosticReport{{Value: lsp318.WorkspaceFullDocumentDiagnosticReport{
		Kind: "full", URI: uri, ResultID: &id, Version: protocol.Some[int32](3), Items: []lsp318.Diagnostic{diag("x")},
	}}}
	if err := s.ApplyWorkspace(first); err != nil {
		t.Fatal(err)
	}
	prev := s.PreviousResultIDs()
	if len(prev) != 1 || prev[0].Value != "w1" {
		t.Fatalf("previous result ids = %+v", prev)
	}
	again := []lsp318.WorkspaceDocumentDiagnosticReport{{Value: lsp318.WorkspaceUnchangedDocumentDiagnosticReport{
		Kind: "unchanged", URI: uri, ResultID: "w1", Version: protocol.NullOf[int32](),
	}}}
	if err := s.ApplyWorkspace(again); err != nil {
		t.Fatal(err)
	}
	e, _ := s.Get(uri)
	if len(e.Diagnostics) != 1 || *e.Version != 3 || e.Source != diagstore.Workspace || e.Unchanged != 1 {
		t.Fatalf("entry = %+v", e)
	}
}

// The settle tests run in a synctest bubble: time moves only when every
// goroutine is blocked, so the waits below are exact and take no real
// time.

func TestSettleWaitsForTheQuietPeriod(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := diagstore.New()
		start := time.Now()
		go func() {
			for i := range int32(3) {
				time.Sleep(100 * time.Millisecond)
				publish(s, i+1, "d")
			}
		}()
		e, err := s.Settle(t.Context(), diagstore.SettleOptions{URI: uri, Quiet: 250 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		// The last publish lands at 300ms; quiet for 250ms after it.
		if got := time.Since(start); got != 550*time.Millisecond {
			t.Fatalf("settled after %v, want 550ms", got)
		}
		if *e.Version != 3 || e.Reports != 3 {
			t.Fatalf("entry = %+v", e)
		}
	})
}

func TestSettleWaitsForTheVersion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := diagstore.New()
		publish(s, 1, "old")
		go func() {
			time.Sleep(time.Second)
			publish(s, 2, "new")
		}()
		start := time.Now()
		want := int32(2)
		e, err := s.Settle(t.Context(), diagstore.SettleOptions{URI: uri, Version: &want, Quiet: 100 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		if got := time.Since(start); got != 1100*time.Millisecond {
			t.Fatalf("settled after %v, want 1.1s", got)
		}
		if text(e.Diagnostics[0]) != "new" {
			t.Fatalf("entry = %+v", e)
		}
	})
}

func TestSettleAcceptsAnUnversionedPublish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := diagstore.New()
		s.Publish(lsp318.PublishDiagnosticsParams{URI: uri, Diagnostics: []lsp318.Diagnostic{diag("d")}})
		want := int32(4)
		e, err := s.Settle(t.Context(), diagstore.SettleOptions{URI: uri, Version: &want, Quiet: 100 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		if e.Version != nil || text(e.Diagnostics[0]) != "d" {
			t.Fatalf("entry = %+v", e)
		}
	})
}

func TestSettleWaitsForProgressToEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := diagstore.New()
		s.BeginWork("index")
		publish(s, 1, "d")
		go func() {
			time.Sleep(2 * time.Second)
			s.EndWork("index")
		}()
		start := time.Now()
		if _, err := s.Settle(t.Context(), diagstore.SettleOptions{Quiet: 100 * time.Millisecond}); err != nil {
			t.Fatal(err)
		}
		// Ending the work is itself a change, so the quiet period follows it.
		if got := time.Since(start); got != 2100*time.Millisecond {
			t.Fatalf("settled after %v, want 2.1s", got)
		}
		s.BeginWork("again")
		start = time.Now()
		if _, err := s.Settle(t.Context(), diagstore.SettleOptions{Quiet: 100 * time.Millisecond, IgnoreProgress: true}); err != nil {
			t.Fatal(err)
		}
		if got := time.Since(start); got != 100*time.Millisecond {
			t.Fatalf("ignoring progress settled after %v", got)
		}
	})
}

func TestUnchangedDoesNotRestartTheQuietPeriod(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := diagstore.New()
		if err := s.ApplyDocument(uri, nil, full("r1", "d")); err != nil {
			t.Fatal(err)
		}
		go func() {
			time.Sleep(50 * time.Millisecond)
			_ = s.ApplyDocument(uri, nil, unchanged("r1"))
		}()
		start := time.Now()
		if _, err := s.Settle(t.Context(), diagstore.SettleOptions{URI: uri, Quiet: 100 * time.Millisecond}); err != nil {
			t.Fatal(err)
		}
		if got := time.Since(start); got != 100*time.Millisecond {
			t.Fatalf("settled after %v, want 100ms", got)
		}
	})
}

func TestSettleReportsWhatWasMissing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := diagstore.New()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := s.Settle(ctx, diagstore.SettleOptions{URI: uri})
		ns, ok := errors.AsType[*diagstore.NotSettledError](err)
		if !ok || !errors.Is(err, context.DeadlineExceeded) || ns.Reason != "no diagnostics yet for "+uri {
			t.Fatalf("err = %v", err)
		}
	})
}
