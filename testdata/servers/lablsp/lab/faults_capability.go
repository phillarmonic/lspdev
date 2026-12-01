package lab

import (
	"encoding/json/jsontext"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// Capability faults: a server that breaks the promises of its initialize
// result, or uses client features the client never offered.
var (
	faultHoverMethodNotFound = register("capability.hover-method-not-found",
		"advertises hoverProvider but fails textDocument/hover with MethodNotFound")
	faultUnofferedProgress = register("capability.unoffered-progress",
		"sends window/workDoneProgress/create after initialized even when the client lacks window.workDoneProgress")
	faultUnofferedRegistration = register("capability.unoffered-registration",
		"registers its file watcher dynamically even when the client did not set didChangeWatchedFiles.dynamicRegistration")
	faultSnippetWithoutSupport = register("capability.snippet-without-support",
		"answers completion with a snippet item whatever the client's snippetSupport")
	faultMarkdownHover = register("capability.markdown-hover",
		"answers hover in Markdown even when the client accepts only plain text")
	faultUnofferedEncoding = register("capability.unoffered-encoding",
		"picks the utf-8 position encoding even when the client did not offer it")
	faultTokenOutsideLegend = register("capability.token-outside-legend",
		"answers semanticTokens/full with a token type index past the end of its legend")
	faultUnlistedCommand = register("capability.unlisted-command",
		"returns a code action command that executeCommandProvider does not list")
)

// capabilityFault answers a request the way a capability fault says. A
// nil value and error means no fault applies.
func (s *server) capabilityFault(m *jsonrpc.Message) (jsontext.Value, error) {
	switch {
	case m.Method == "textDocument/hover" && s.faults.on(faultHoverMethodNotFound):
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeMethodNotFound, Message: "lab fault: method not found: " + m.Method}
	case m.Method == "textDocument/hover" && s.faults.on(faultMarkdownHover):
		return jsontext.Value(`{"contents":{"kind":"markdown","value":"**let** x"}}`), nil
	case m.Method == "textDocument/completion" && s.faults.on(faultSnippetWithoutSupport):
		return jsontext.Value(`{"isIncomplete":false,"items":[{"label":"let","insertText":"let ${1:name} = $0","insertTextFormat":2}]}`), nil
	case m.Method == "textDocument/semanticTokens/full" && s.faults.on(faultTokenOutsideLegend):
		return jsontext.Value(`{"data":[0,0,3,4,0]}`), nil // type 4 of a 4-type legend
	case m.Method == "textDocument/codeAction" && s.faults.on(faultUnlistedCommand):
		return jsontext.Value(`[{"title":"Run lab","command":"lab.unlisted"}]`), nil
	}
	return nil, nil
}

// unofferedEncoding is the encoding the unoffered-encoding fault forces.
func (s *server) unofferedEncoding() (document.Encoding, bool) {
	return document.UTF8, s.faults.on(faultUnofferedEncoding)
}
