package proxy_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"io"
	"reflect"
	"strings"
	"testing"

	appproxy "github.com/phillarmonic/lspdev/internal/app/proxy"
	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/proxy"
	"github.com/phillarmonic/lspdev/internal/testkit"
	"github.com/phillarmonic/lspdev/internal/trace"
)

const (
	uri = "file:///w/main.lab"
	doc = "let x = 1\nlet y = x + z\n"
)

// editorSession plays an editor: it opens a document, asks for a hover,
// and ends the session properly. It returns the hover answer.
func editorSession(t *testing.T, target session.Target) jsontext.Value {
	t.Helper()
	ctx := t.Context()
	s, err := session.Open(ctx, target, client.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Client.DidOpen(ctx, uri, "lab", doc); err != nil {
		t.Fatal(err)
	}
	hover, err := s.Client.Request[jsontext.Value](ctx, "textDocument/hover", map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 1, "character": 8},
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := s.Close(ctx)
	if err != nil || st.Code != 0 {
		t.Fatalf("close: %+v %v", st, err)
	}
	return hover
}

type proxied struct {
	sum    *appproxy.Summary
	err    error
	stderr bytes.Buffer
	report bytes.Buffer
	record bytes.Buffer
}

// throughProxy is a session target whose server is lspdev proxy in front
// of the lab: the editor talks to the proxy exactly as it would to a
// server it launched.
func throughProxy(t *testing.T, p *proxied, redact bool, faults ...string) session.Target {
	t.Helper()
	server := session.Target{Argv: testkit.LabSpec(t, faults...).Argv, Spec: "3.17"}
	return session.Target{Spec: "3.17", Client: "vscode", Serve: func(ctx context.Context, stream io.ReadWriteCloser) error {
		// An editor ends a session by closing its pipes, not by
		// cancelling lspdev, so only the stream closing ends this one.
		p.sum, p.err = appproxy.Run(context.WithoutCancel(ctx), server, stream, stream, appproxy.Options{
			Stderr: &p.stderr,
			Report: &p.report,
			Record: &p.record,
			Redact: redact,
		})
		return nil
	}}
}

func TestFaultIsReportedWithoutTouchingTheSession(t *testing.T) {
	const fault = "semantic.hover-range-elsewhere"
	direct := editorSession(t, session.Target{Argv: testkit.LabSpec(t, fault).Argv, Spec: "3.17", Client: "vscode"})
	var p proxied
	via := editorSession(t, throughProxy(t, &p, false, fault))
	// The lab writes map keys in random order, so compare values; the
	// proxy package proves the bytes pass through exactly.
	if !sameJSON(direct, via) {
		t.Fatalf("the proxy changed the answer:\ndirect %s\nproxy  %s", direct, via)
	}
	if p.sum == nil || p.sum.Result.Ended == proxy.Cancelled || !p.sum.SentExit {
		t.Fatalf("summary %+v, err %v", p.sum, p.err)
	}
	if c := p.sum.Result.ExitCode; c == nil || *c != 0 {
		t.Fatalf("server exit %v", c)
	}
	var rules []string
	for _, v := range p.sum.Report.Violations {
		rules = append(rules, v.Rule)
	}
	if len(rules) != 1 || rules[0] != "LSP-SEM-008" {
		t.Fatalf("violations %v\nstderr %s", rules, p.stderr.String())
	}
	// LSP-SEM-008 is info-level, so it is reported and the exit stays 0.
	if p.err != nil {
		t.Fatalf("err %v (class %d)", p.err, errclass.ExitCode(p.err))
	}
	// The report got the violation as a JSON line, as it happened.
	line := strings.TrimSpace(p.report.String())
	if strings.Count(line, "\n") != 0 || !strings.Contains(line, `"rule":"LSP-SEM-008"`) || !strings.Contains(line, `"from":"server"`) {
		t.Fatalf("report %q", line)
	}
	if !strings.Contains(p.stderr.String(), "0 errors, 0 warnings, 1 info") {
		t.Fatalf("stderr %q", p.stderr.String())
	}
	// The recording holds every frame, and its documents rebuild.
	rec, err := trace.Read(&p.record)
	if err != nil {
		t.Fatal(err)
	}
	if uint64(len(rec.Entries)) != p.sum.Result.Frames || rec.Header.Spec != "3.17" {
		t.Fatalf("%d entries for %d frames, header %+v", len(rec.Entries), p.sum.Result.Frames, rec.Header)
	}
	if _, err := trace.Rebuild(rec); err != nil {
		t.Fatal(err)
	}
}

func sameJSON(a, b jsontext.Value) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

func TestCleanServerHasNoViolations(t *testing.T) {
	var p proxied
	editorSession(t, throughProxy(t, &p, true))
	if p.err != nil || len(p.sum.Report.Violations) != 0 || p.report.Len() != 0 {
		t.Fatalf("err %v, violations %+v", p.err, p.sum.Report.Violations)
	}
	rec, err := trace.Read(&p.record)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.Header.Redacted || bytes.Contains(p.record.Bytes(), []byte("let x")) {
		t.Fatal("the recording is not redacted")
	}
}

func TestServerThatNeverStartsIsAConnectionError(t *testing.T) {
	_, err := appproxy.Run(t.Context(), session.Target{Argv: []string{"/nonexistent/lsp"}}, io.NopCloser(strings.NewReader("")), io.Discard, appproxy.Options{})
	if errclass.ExitCode(err) != errclass.ExitConnection || !errclass.IsRendered(err) {
		t.Fatalf("%v (class %d)", err, errclass.ExitCode(err))
	}
}

func TestEditorShapeOnly(t *testing.T) {
	for _, c := range []struct {
		rule string
		from engine.Side
		want bool
	}{
		{"LSP-SEM-001", engine.Server, true},
		{"LSP-SEM-001", engine.Client, false},
		{"LSP-LIFE-001", engine.Client, false},
		{"LSP-SHAPE-001", engine.Client, true},
		{"LSP-BASE-001", engine.Client, true},
		{"LSP-BASE-003", engine.Client, false},
		{"LSP-LIFE-004", 0, true},
	} {
		if appproxy.EditorShapeOnly(engine.Violation{Rule: c.rule, From: c.from}) != c.want {
			t.Errorf("%+v", c)
		}
	}
}
