package semantic_test

import (
	json "encoding/json/v2"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// TestRangeFromAnEarlierTextIsNotAViolation replays a race lspdev fuzz
// found: the client closes a document and opens it again, shorter, at
// the same version, before the server's diagnostics for the first text
// arrive. Those diagnostics fit the earlier text, so they break nothing.
// A range that fits no recent text still does.
func TestRangeFromAnEarlierTextIsNotAViolation(t *testing.T) {
	e, err := engine.New(engine.Options{Version: "3.17"})
	if err != nil {
		t.Fatal(err)
	}
	seq := uint64(0)
	send := func(dir jsonrpc.Direction, id int64, method string, body map[string]any) {
		t.Helper()
		m := &jsonrpc.Message{JSONRPC: "2.0", Method: method}
		if id > 0 {
			i := jsonrpc.NumberID(id)
			m.ID = &i
		}
		raw, merr := json.Marshal(body)
		if merr != nil {
			t.Fatal(merr)
		}
		if method == "" {
			m.Result = raw
		} else {
			m.Params = raw
		}
		seq++
		e.Observe(jsonrpc.Event{Message: m, Seq: seq, Direction: dir})
	}
	const uri = "file:///w/b.lab"
	long := strings.Repeat("let x = 1\n", 12)
	send(jsonrpc.Outbound, 1, "initialize", map[string]any{"processId": nil, "rootUri": nil, "capabilities": map[string]any{}})
	send(jsonrpc.Inbound, 1, "", map[string]any{"capabilities": map[string]any{"textDocumentSync": 2}})
	send(jsonrpc.Outbound, 0, "initialized", map[string]any{})
	send(jsonrpc.Outbound, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "languageId": "lab", "version": 1, "text": long}})
	send(jsonrpc.Outbound, 0, "textDocument/didClose", map[string]any{"textDocument": map[string]any{"uri": uri}})
	send(jsonrpc.Outbound, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "languageId": "lab", "version": 1, "text": "let x = 1\n"}})
	diag := func(line int) map[string]any {
		r := map[string]any{"start": map[string]any{"line": line, "character": 0}, "end": map[string]any{"line": line, "character": 3}}
		return map[string]any{"uri": uri, "version": 1, "diagnostics": []any{map[string]any{"range": r, "message": "m"}}}
	}
	send(jsonrpc.Inbound, 0, "textDocument/publishDiagnostics", diag(11))
	if vs := sem001(e.Violations()); len(vs) != 0 {
		t.Fatalf("a range from the earlier text: %+v", vs)
	}
	send(jsonrpc.Inbound, 0, "textDocument/publishDiagnostics", diag(40))
	if vs := sem001(e.Violations()); len(vs) != 1 || !strings.Contains(vs[0].Message, "or any recent version") {
		t.Fatalf("a range that fits no text: %+v", vs)
	}
}

// TestEditForAVersionSinceTheRequest: a server that read a change made
// after a request may answer for that version, even when the client has
// moved on again. A version older than the request is still wrong.
func TestEditForAVersionSinceTheRequest(t *testing.T) {
	e, err := engine.New(engine.Options{Version: "3.17"})
	if err != nil {
		t.Fatal(err)
	}
	seq := uint64(0)
	send := func(dir jsonrpc.Direction, id int64, method string, body any) {
		t.Helper()
		m := &jsonrpc.Message{JSONRPC: "2.0", Method: method}
		if id > 0 {
			i := jsonrpc.NumberID(id)
			m.ID = &i
		}
		raw, merr := json.Marshal(body)
		if merr != nil {
			t.Fatal(merr)
		}
		if method == "" {
			m.Result = raw
		} else {
			m.Params = raw
		}
		seq++
		e.Observe(jsonrpc.Event{Message: m, Seq: seq, Direction: dir})
	}
	const uri = "file:///w/a.lab"
	change := func(v int) {
		send(jsonrpc.Outbound, 0, "textDocument/didChange", map[string]any{
			"textDocument":   map[string]any{"uri": uri, "version": v},
			"contentChanges": []any{map[string]any{"text": "let x = 1\n"}},
		})
	}
	version := 1
	// action requests code actions, makes two changes while the request
	// is out, and answers with an edit for version v.
	action := func(id int64, v int) {
		send(jsonrpc.Outbound, id, "textDocument/codeAction", map[string]any{
			"textDocument": map[string]any{"uri": uri},
			"range":        map[string]any{"start": map[string]any{"line": 0, "character": 0}, "end": map[string]any{"line": 0, "character": 0}},
			"context":      map[string]any{"diagnostics": []any{}},
		})
		version++
		change(version)
		version++
		change(version)
		edit := map[string]any{"textDocument": map[string]any{"uri": uri, "version": v}, "edits": []any{}}
		send(jsonrpc.Inbound, id, "", []any{map[string]any{"title": "t", "edit": map[string]any{"documentChanges": []any{edit}}}})
	}
	send(jsonrpc.Outbound, 1, "initialize", map[string]any{"processId": nil, "rootUri": nil, "capabilities": map[string]any{}})
	send(jsonrpc.Inbound, 1, "", map[string]any{"capabilities": map[string]any{"textDocumentSync": 2}})
	send(jsonrpc.Outbound, 0, "initialized", map[string]any{})
	send(jsonrpc.Outbound, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "languageId": "lab", "version": 1, "text": "let x = 1\n"}})
	action(2, 2) // sent at version 1, answered for 2, client now at 3
	if vs := rule(e.Violations(), "LSP-SEM-005"); len(vs) != 0 {
		t.Fatalf("an edit for a version since the request: %+v", vs)
	}
	action(3, 2) // sent at version 3, answered for 2, client now at 5
	if vs := rule(e.Violations(), "LSP-SEM-005"); len(vs) != 1 {
		t.Fatalf("an edit for a version before the request: %+v", vs)
	}
}

func sem001(vs []engine.Violation) []engine.Violation { return rule(vs, "LSP-SEM-001") }

func rule(vs []engine.Violation, id string) []engine.Violation {
	var out []engine.Violation
	for _, v := range vs {
		if v.Rule == id {
			out = append(out, v)
		}
	}
	return out
}
