package capability_test

import (
	"encoding/json/jsontext"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/conformance/conftest"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/capability"
)

var (
	td       = map[string]any{"uri": conftest.LabURI}
	hover    = map[string]any{"textDocument": td, "position": map[string]any{"line": 1, "character": 0}}
	complete = map[string]any{"textDocument": td, "position": map[string]any{"line": 1, "character": 0}}
	tokens   = map[string]any{"textDocument": td}
	actions  = map[string]any{
		"textDocument": td,
		"range":        map[string]any{"start": map[string]any{"line": 0, "character": 0}, "end": map[string]any{"line": 0, "character": 1}},
		"context":      map[string]any{"diagnostics": []any{}},
	}
)

// caps resolves a built-in client profile for a version.
func caps(t *testing.T, profile, version string) jsontext.Value {
	t.Helper()
	c, err := clientprofile.Resolve(clientprofile.Cell{Profile: profile, Spec: version})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// session initializes with caps, waits for what the server sends after
// initialized, opens the lab document, sends requests, and shuts down.
func session(t *testing.T, version string, caps any, await []string, calls [][2]any, faults ...string) *engine.Report {
	t.Helper()
	r := conftest.Start(t, version, faults...)
	r.InitializeWith(caps)
	for _, m := range await {
		r.Await(m)
	}
	r.OpenLab()
	for _, c := range calls {
		_, _ = r.Call(0, c[0].(string), c[1])
	}
	r.Shutdown(true)
	return r.Report()
}

var everyCall = [][2]any{
	{"textDocument/hover", hover},
	{"textDocument/completion", complete},
	{"textDocument/semanticTokens/full", tokens},
	{"textDocument/codeAction", actions},
}

func TestCleanLabKeepsItsPromises(t *testing.T) {
	for _, v := range engine.Versions {
		t.Run(v+"/full", func(t *testing.T) {
			conftest.ExpectNone(t, conftest.Start(t, v).Full())
		})
		for _, p := range []string{"minimal", "maximal", "vscode", "neovim"} {
			t.Run(v+"/"+p, func(t *testing.T) {
				conftest.ExpectNone(t, session(t, v, caps(t, p, v), nil, everyCall))
			})
		}
	}
}

func TestFaults(t *testing.T) {
	empty := map[string]any{}
	tests := []struct {
		caps                      any
		fault, rule, path, needle string
		await                     []string
		calls                     [][2]any
	}{
		{RichCapsWithoutStartup(), "capability.hover-method-not-found", "LSP-CAP-001", "/error/code", "advertised hoverProvider", nil, [][2]any{{"textDocument/hover", hover}}},
		{empty, "capability.unoffered-progress", "LSP-CAP-002", "/method", "did not advertise window.workDoneProgress", []string{"$/progress", "$/progress", "$/progress"}, nil},
		{empty, "capability.unoffered-registration", "LSP-CAP-003", "/params/registrations/0/method", "workspace.didChangeWatchedFiles.dynamicRegistration", []string{"client/registerCapability"}, nil},
		{empty, "capability.snippet-without-support", "LSP-CAP-004", "/result/items/0/insertTextFormat", "no snippetSupport", nil, [][2]any{{"textDocument/completion", complete}}},
		{empty, "capability.markdown-hover", "LSP-CAP-005", "/result/contents/kind", "does not list markdown", nil, [][2]any{{"textDocument/hover", hover}}},
		{empty, "capability.unoffered-encoding", "LSP-CAP-006", "/result/capabilities/positionEncoding", "picked utf-8", nil, nil},
		{empty, "capability.token-outside-legend", "LSP-CAP-007", "/result/data/3", "legend has 4 token types", nil, [][2]any{{"textDocument/semanticTokens/full", tokens}}},
		{empty, "capability.unlisted-command", "LSP-CAP-008", "/result/0/command", `"lab.unlisted"`, nil, [][2]any{{"textDocument/codeAction", actions}}},
	}
	for _, tt := range tests {
		for _, v := range engine.Versions {
			t.Run(tt.fault+"/"+v, func(t *testing.T) {
				got := conftest.ExpectOne(t, session(t, v, tt.caps, tt.await, tt.calls, tt.fault), tt.rule)
				if got.Path != tt.path || !strings.Contains(got.Message, tt.needle) || got.From != engine.Server {
					t.Fatalf("violation = %+v", got)
				}
			})
		}
	}
}

// RichCapsWithoutStartup offers Markdown hover and nothing that makes the
// lab server send requests after initialized.
func RichCapsWithoutStartup() map[string]any {
	return map[string]any{"textDocument": map[string]any{"hover": map[string]any{"contentFormat": []string{"markdown"}}}}
}

// The snippet fault is a violation for a client without snippet support
// and none for one with it.
func TestSnippetRuleFollowsTheProfile(t *testing.T) {
	for _, v := range engine.Versions {
		t.Run(v, func(t *testing.T) {
			calls := [][2]any{{"textDocument/completion", complete}}
			conftest.ExpectOne(t, session(t, v, caps(t, "minimal", v), nil, calls, "capability.snippet-without-support"), "LSP-CAP-004")
			maximal := session(t, v, caps(t, "maximal", v), nil, calls, "capability.snippet-without-support")
			if got := conftest.Only(maximal, "LSP-CAP-004"); len(got) != 0 {
				t.Fatalf("maximal profile: %+v", got)
			}
		})
	}
}
