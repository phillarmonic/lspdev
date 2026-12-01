package replay_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"io"
	"os"
	"testing"

	appproxy "github.com/phillarmonic/lspdev/internal/app/proxy"
	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/testkit"
	"github.com/phillarmonic/lspdev/internal/trace"
)

// labRecording is the recording the converter and replay tests share,
// captured from the lab server through lspdev proxy.
const labRecording = "../../testdata/recordings/lab-session.jsonl"

// labServer is the command the recording names, relative to the module
// root, in place of the temporary binary it was captured from.
var labServer = []string{"go", "run", "./testdata/servers/lablsp"}

// TestCaptureLabRecording rewrites testdata/recordings/lab-session.jsonl
// when LSPDEV_RECORD=1. An editor session runs through the proxy in
// front of the lab: it opens a document, asks for everything the lab
// answers, edits the document, and asks again.
func TestCaptureLabRecording(t *testing.T) {
	if os.Getenv("LSPDEV_RECORD") != "1" {
		t.Skip("set LSPDEV_RECORD=1 to capture the recording again")
	}
	var record, stderr bytes.Buffer
	server := session.Target{Argv: testkit.LabSpec(t).Argv, Spec: "3.17"}
	via := session.Target{Spec: "3.17", Client: "vscode", Root: "/w", Serve: func(ctx context.Context, stream io.ReadWriteCloser) error {
		_, err := appproxy.Run(context.WithoutCancel(ctx), server, stream, stream, appproxy.Options{Stderr: &stderr, Record: &record})
		return err
	}}
	editor(t, via)
	rec, err := trace.Read(&record)
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr.String())
	}
	rec.Header.Server = labServer
	b, err := trace.Encode(rec)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(labRecording, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func editor(t *testing.T, target session.Target) {
	t.Helper()
	ctx := t.Context()
	s, err := session.Open(ctx, target, client.Config{})
	if err != nil {
		t.Fatal(err)
	}
	const uri = "file:///w/main.lab"
	at := func(line, char int) map[string]any {
		return map[string]any{"textDocument": map[string]any{"uri": uri}, "position": map[string]any{"line": line, "character": char}}
	}
	doc := map[string]any{"textDocument": map[string]any{"uri": uri}}
	if err = s.Client.DidOpen(ctx, uri, "lab", "let x = 1\nlet y = x + z\ny\n"); err != nil {
		t.Fatal(err)
	}
	ask := func(method string, params any) {
		t.Helper()
		if _, rerr := s.Client.Request[jsontext.Value](ctx, method, params); rerr != nil {
			t.Fatalf("%s: %v", method, rerr)
		}
	}
	ask("textDocument/hover", at(1, 8))
	ask("textDocument/definition", at(1, 8))
	ask("textDocument/references", map[string]any{"textDocument": map[string]any{"uri": uri}, "position": map[string]any{"line": 0, "character": 4}, "context": map[string]any{"includeDeclaration": true}})
	ask("textDocument/completion", at(2, 1))
	ask("textDocument/documentSymbol", doc)
	ask("textDocument/diagnostic", doc)
	ask("textDocument/foldingRange", doc)
	z := document.Range{Start: document.Position{Line: 1, Character: 12}, End: document.Position{Line: 1, Character: 13}}
	if err = s.Client.DidChange(ctx, uri, document.Change{Range: &z, Text: "x"}); err != nil {
		t.Fatal(err)
	}
	ask("textDocument/hover", at(1, 12))
	ask("textDocument/diagnostic", doc)
	ask("textDocument/formatting", map[string]any{"textDocument": map[string]any{"uri": uri}, "options": map[string]any{"tabSize": 4, "insertSpaces": true}})
	if err = s.Client.DidClose(ctx, uri); err != nil {
		t.Fatal(err)
	}
	if st, cerr := s.Close(ctx); cerr != nil || st.Code != 0 {
		t.Fatalf("close: %+v %v", st, cerr)
	}
}
