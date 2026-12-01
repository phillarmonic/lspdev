package testkit

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/metamodel"
	"github.com/phillarmonic/lspdev/internal/shape"
)

// richCaps is a client that supports everything the lab server can vary
// on, so every branch of its answers is exercised.
var richCaps = map[string]any{
	"general": map[string]any{"positionEncodings": []string{"utf-16"}},
	"workspace": map[string]any{
		"applyEdit":     true,
		"workspaceEdit": map[string]any{"documentChanges": true},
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

// TestLabSmoke runs initialize, hover, and shutdown over stdio.
func TestLabSmoke(t *testing.T) {
	s := startLab(t, LabSpec(t))
	s.open(map[string]any{})
	res := decodeJSON[struct {
		Contents struct {
			Kind  string `json:"kind"`
			Value string `json:"value"`
		} `json:"contents"`
	}](t, s.call("textDocument/hover", position(1, 8)))
	if res.Contents.Kind != "plaintext" || res.Contents.Value != "let x = 1" {
		t.Fatalf("hover %+v", res.Contents)
	}
	if code := s.shutdown(); code != 0 {
		t.Fatalf("exit code %d after shutdown", code)
	}
}

// TestLabPanicFaultIgnoresTheURI: the fault fires on the text an edit
// inserts, not on any marker in the message. A Windows runner's short temp
// path (C:\Users\RUNNER~1\...) puts the marker in every document URI there,
// which used to crash every edit and made a shrunk reproducer unreplayable.
func TestLabPanicFaultIgnoresTheURI(t *testing.T) {
	s := startLab(t, LabSpec(t, "stress.panic-on-edit"))
	s.open(map[string]any{})
	uri := "file:///lab/RUNNER~1/main.lab"
	s.notify("textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{"uri": uri, "languageId": "lab", "version": 1, "text": "let x = 1\n"},
	})
	s.notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": 2},
		"contentChanges": []any{map[string]any{"text": "let y = 2\n"}},
	})
	// The server still answers, so the fault did not fire on the URI.
	s.call("textDocument/hover", map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 0, "character": 4},
	})
	if code := s.shutdown(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}

// TestLabAnswersEveryAdvertisedMethod is the acceptance check: with no
// faults, every method the lab server advertises answers with a result
// the 3.17 metaModel accepts, and so do the messages it sends unasked.
func TestLabAnswersEveryAdvertisedMethod(t *testing.T) {
	model, err := metamodel.Load("3.17")
	if err != nil {
		t.Fatal(err)
	}
	v := shape.New(model, shape.Options{Strict: true})
	s := startLab(t, LabSpec(t))
	initResult := s.open(richCaps)
	check(t, v, "initialize", initResult)

	advertised := decodeJSON[struct {
		Capabilities map[string]jsontext.Value `json:"capabilities"`
	}](t, initResult).Capabilities
	td := map[string]any{"uri": labURI}
	calls := []struct {
		params     any
		capability string
		method     string
	}{
		{capability: "hoverProvider", method: "textDocument/hover", params: position(1, 8)},
		{capability: "completionProvider", method: "textDocument/completion", params: position(2, 0)},
		{capability: "definitionProvider", method: "textDocument/definition", params: position(1, 8)},
		{capability: "referencesProvider", method: "textDocument/references", params: withContext(position(0, 4))},
		{capability: "documentSymbolProvider", method: "textDocument/documentSymbol", params: map[string]any{"textDocument": td}},
		{capability: "renameProvider", method: "textDocument/rename", params: withName(position(0, 4), "renamed")},
		{capability: "documentFormattingProvider", method: "textDocument/formatting", params: map[string]any{
			"textDocument": td, "options": map[string]any{"tabSize": 4, "insertSpaces": true},
		}},
		{capability: "semanticTokensProvider", method: "textDocument/semanticTokens/full", params: map[string]any{"textDocument": td}},
		{capability: "foldingRangeProvider", method: "textDocument/foldingRange", params: map[string]any{"textDocument": td}},
		{capability: "diagnosticProvider", method: "textDocument/diagnostic", params: map[string]any{"textDocument": td}},
		{capability: "codeActionProvider", method: "textDocument/codeAction", params: map[string]any{
			"textDocument": td,
			"range":        rangeOf(1, 12, 1, 13),
			"context":      map[string]any{"diagnostics": []any{}},
		}},
	}
	exercised := map[string]bool{"textDocumentSync": true, "positionEncoding": true}
	results := map[string]jsontext.Value{}
	for _, c := range calls {
		if _, ok := advertised[c.capability]; !ok {
			t.Errorf("%s is not advertised", c.capability)
			continue
		}
		exercised[c.capability] = true
		res := s.call(c.method, c.params)
		if string(res) == "null" {
			t.Errorf("%s answered null for a position that has a result", c.method)
		}
		check(t, v, c.method, res)
		results[c.method] = res
	}

	// The resolve requests take back what the first round returned.
	items := decodeJSON[struct {
		Items []jsontext.Value `json:"items"`
	}](t, results["textDocument/completion"]).Items
	check(t, v, "completionItem/resolve", s.call("completionItem/resolve", items[len(items)-1]))
	actions := decodeJSON[[]jsontext.Value](t, results["textDocument/codeAction"])
	if len(actions) != 2 {
		t.Fatalf("code actions %s", results["textDocument/codeAction"])
	}
	resolved := s.call("codeAction/resolve", actions[0])
	check(t, v, "codeAction/resolve", resolved)
	if !bytes.Contains(resolved, []byte(`"edit"`)) {
		t.Fatalf("resolve added no edit: %s", resolved)
	}

	// executeCommand makes the server call workspace/applyEdit back.
	exercised["executeCommandProvider"] = true
	check(t, v, "workspace/executeCommand", s.call("workspace/executeCommand", map[string]any{
		"command": "lab.defineAll", "arguments": []string{labURI},
	}))
	applyEdit := s.waitFor("workspace/applyEdit")
	checkParams(t, v, "workspace/applyEdit", applyEdit.Params)
	checkParams(t, v, "textDocument/publishDiagnostics", s.waitFor("textDocument/publishDiagnostics").Params)

	for name := range advertised {
		if !exercised[name] {
			t.Errorf("advertised capability %s has no test call", name)
		}
	}
	if code := s.shutdown(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}

// TestLabUnknownFault is the acceptance check for fault names.
func TestLabUnknownFault(t *testing.T) {
	cmd := exec.Command(LabLSP(t), "--fault", "hover.no-such-fault")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exit.ExitCode() != 2 {
		t.Fatalf("err %v, stderr %s", err, stderr.String())
	}
	msg := stderr.String()
	for _, want := range []string{`unknown fault "hover.no-such-fault"`, "known faults:", "hover.byte-columns", "lifecycle.exit-zero-without-shutdown"} {
		if !strings.Contains(msg, want) {
			t.Errorf("stderr lacks %q:\n%s", want, msg)
		}
	}
}

func TestLabListFaults(t *testing.T) {
	out, err := exec.Command(LabLSP(t), "--list-faults").Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "hover.missing-contents\t") {
		t.Fatalf("list:\n%s", out)
	}
}

func check(t *testing.T, v *shape.Validator, method string, result jsontext.Value) {
	t.Helper()
	vs, err := v.Result(method, result)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	for _, x := range vs {
		t.Errorf("%s result %s: %s %s", method, x.Path, x.Kind, x.Message)
	}
}

func checkParams(t *testing.T, v *shape.Validator, method string, params jsontext.Value) {
	t.Helper()
	vs, err := v.Params(method, params)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	for _, x := range vs {
		t.Errorf("%s params %s: %s %s", method, x.Path, x.Kind, x.Message)
	}
}

func position(line, char int) map[string]any {
	return map[string]any{
		"textDocument": map[string]any{"uri": labURI},
		"position":     map[string]any{"line": line, "character": char},
	}
}

func withContext(p map[string]any) map[string]any {
	p["context"] = map[string]any{"includeDeclaration": true}
	return p
}

func withName(p map[string]any, name string) map[string]any {
	p["newName"] = name
	return p
}

func rangeOf(l1, c1, l2, c2 int) map[string]any {
	return map[string]any{
		"start": map[string]any{"line": l1, "character": c1},
		"end":   map[string]any{"line": l2, "character": c2},
	}
}
