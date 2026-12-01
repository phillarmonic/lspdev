package conftest

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"time"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// FullURI is the document Full opens: a definition, a use, an undefined
// name, a non-BMP character in a comment, and a line the formatter
// rewrites.
const (
	FullURI  = "file:///lab/full.lab"
	fullText = "let x=1   \nlet y = x + z # 𝄞 note\ny\n"
)

// RichCaps are client capabilities that make the lab server use every
// feature it has: dynamic registration, configuration, progress, Markdown
// hover, resolvable code actions, and versioned workspace edits.
var RichCaps = map[string]any{
	"general": map[string]any{"positionEncodings": []string{"utf-16"}},
	"window":  map[string]any{"workDoneProgress": true},
	"workspace": map[string]any{
		"applyEdit":             true,
		"configuration":         true,
		"workspaceEdit":         map[string]any{"documentChanges": true},
		"didChangeWatchedFiles": map[string]any{"dynamicRegistration": true},
	},
	"textDocument": map[string]any{
		"hover": map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
		"codeAction": map[string]any{
			"codeActionLiteralSupport": map[string]any{"codeActionKind": map[string]any{"valueSet": []string{"quickfix", "source.fixAll"}}},
			"resolveSupport":           map[string]any{"properties": []string{"edit"}},
			"dataSupport":              true,
		},
	},
}

// answer is the client side of the requests the lab server sends.
func answer(_ context.Context, m *jsonrpc.Message) (any, error) {
	switch m.Method {
	case "client/registerCapability", "window/workDoneProgress/create":
		return nil, nil //nolint:nilnil // a null result is the answer
	case "workspace/configuration":
		var p struct {
			Items []jsontext.Value `json:"items"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		return make([]any, len(p.Items)), nil
	case "workspace/applyEdit":
		return map[string]any{"applied": true}, nil
	}
	return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeMethodNotFound, Message: "method not found: " + m.Method}
}

// Await waits for the next message from the server with method, skipping
// others.
func (r *Run) Await(method string) {
	r.T.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case m := <-r.got:
			if m == method {
				return
			}
		case <-deadline:
			r.T.Fatalf("the lab server never sent %s", method)
		}
	}
}

// Full runs a session that touches every method the lab server has:
// startup registration, configuration, and progress; every request it
// advertises, the resolve requests, a command that makes it call
// workspace/applyEdit; edits and close; then shutdown and exit.
func (r *Run) Full() *engine.Report {
	r.T.Helper()
	r.MustCall("initialize", map[string]any{"processId": nil, "rootUri": nil, "capabilities": RichCaps})
	r.Notify("initialized", map[string]any{})
	for range 3 {
		r.Await("$/progress") // begin, report, end
	}
	td := map[string]any{"uri": FullURI}
	r.Notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": FullURI, "languageId": "lab", "version": 1, "text": fullText,
	}})
	pos := func(line, char int) map[string]any {
		return map[string]any{"textDocument": td, "position": map[string]any{"line": line, "character": char}}
	}
	refs := pos(0, 4)
	refs["context"] = map[string]any{"includeDeclaration": true}
	rename := pos(0, 4)
	rename["newName"] = "renamed"
	calls := []struct {
		params any
		method string
	}{
		{pos(1, 8), "textDocument/hover"},
		{pos(2, 0), "textDocument/completion"},
		{pos(1, 8), "textDocument/definition"},
		{refs, "textDocument/references"},
		{map[string]any{"textDocument": td}, "textDocument/documentSymbol"},
		{rename, "textDocument/rename"},
		{map[string]any{"textDocument": td, "options": map[string]any{"tabSize": 4, "insertSpaces": true}}, "textDocument/formatting"},
		{map[string]any{"textDocument": td}, "textDocument/semanticTokens/full"},
		{map[string]any{"textDocument": td}, "textDocument/foldingRange"},
		{map[string]any{"textDocument": td}, "textDocument/diagnostic"},
		{map[string]any{"previousResultIds": []any{}}, "workspace/diagnostic"},
	}
	for _, c := range calls {
		r.MustCall(c.method, c.params)
	}

	completion := decode[struct {
		Items []jsontext.Value `json:"items"`
	}](r, r.MustCall("textDocument/completion", pos(2, 0)))
	r.MustCall("completionItem/resolve", completion.Items[len(completion.Items)-1])
	actions := decode[[]jsontext.Value](r, r.MustCall("textDocument/codeAction", map[string]any{
		"textDocument": td,
		"range":        map[string]any{"start": map[string]any{"line": 1, "character": 12}, "end": map[string]any{"line": 1, "character": 13}},
		"context":      map[string]any{"diagnostics": []any{}},
	}))
	r.MustCall("codeAction/resolve", actions[0])

	r.MustCall("workspace/executeCommand", map[string]any{"command": "lab.defineAll", "arguments": []string{FullURI}})
	r.Await("workspace/applyEdit")
	r.Notify("textDocument/didChange", map[string]any{
		"textDocument": map[string]any{"uri": FullURI, "version": 2},
		"contentChanges": []any{map[string]any{
			"range": map[string]any{"start": map[string]any{"line": 2, "character": 0}, "end": map[string]any{"line": 2, "character": 1}},
			"text":  "x",
		}},
	})
	r.Notify("textDocument/didClose", map[string]any{"textDocument": td})
	r.Shutdown(true)
	return r.Report()
}

func decode[T any](r *Run, m *jsonrpc.Message) T {
	r.T.Helper()
	var v T
	if err := json.Unmarshal(m.Result, &v); err != nil {
		r.T.Fatalf("decode %s: %v", m.Result, err)
	}
	return v
}
