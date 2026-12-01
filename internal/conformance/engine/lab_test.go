package engine_test

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/testkit"
)

// hoverRule flags every hover answer, to prove responses are matched to
// their request on a live connection.
type hoverRule struct{}

func (hoverRule) Meta() engine.Meta {
	return engine.Meta{ID: "LSP-TEST-002", Title: "hover seen", Severity: engine.SeverityInfo, Versions: engine.Versions, Section: "textDocument_hover"}
}

func (hoverRule) Check(o *engine.Observation) {
	if o.Request != nil && o.Method == "textDocument/hover" {
		if _, open := o.Session.Document("file:///lab/main.lab"); !open {
			o.Report("", "document not tracked")
			return
		}
		o.ReportURI("file:///lab/main.lab", "/result", "hover answered request #%d with encoding %s", o.RequestSeq, o.Session.Encoding)
	}
}

func TestEngineOnLabSession(t *testing.T) {
	e := newEngine(t, engine.Options{Version: "3.18"}, func() engine.Rule { return hoverRule{} })
	ctx := t.Context()
	s, err := session.Open(ctx, session.Target{Argv: []string{testkit.LabLSP(t)}, Spec: "3.18", Client: "neovim"}, client.Config{Tap: e.Tap()})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Client.DidOpen(ctx, "file:///lab/main.lab", "lab", "let x = 1\nx\n"); err != nil {
		t.Fatal(err)
	}
	params := jsontext.Value(`{"textDocument":{"uri":"file:///lab/main.lab"},"position":{"line":1,"character":0}}`)
	if _, err = s.Client.Request[jsontext.Value](ctx, "textDocument/hover", params); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	r := e.Report()
	if len(r.Violations) != 1 {
		t.Fatalf("violations = %+v", r.Violations)
	}
	v := r.Violations[0]
	if v.From != engine.Server || v.Method != "textDocument/hover" || v.Spec != "3.18" || v.Message[:len("hover answered request #")] != "hover answered request #" {
		t.Fatalf("violation = %+v", v)
	}
	if want := "with encoding utf-8"; v.Message[len(v.Message)-len(want):] != want {
		t.Fatalf("neovim negotiates utf-8: %s", v.Message)
	}
}
