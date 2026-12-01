package capability

import (
	"slices"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// advertisedAnswers: a method the server advertised, including a resolve
// request behind resolveProvider, does not fail with MethodNotFound.
type advertisedAnswers struct{}

func (advertisedAnswers) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-CAP-001", Title: "Advertised methods do not fail with MethodNotFound",
		Severity: engine.SeverityError, Versions: both, Section: "capabilities",
	}
}

func (advertisedAnswers) Check(o *engine.Observation) {
	m := o.Message
	if o.Request == nil || o.From != engine.Server || m.Error == nil || m.Error.Code != jsonrpc.CodeMethodNotFound {
		return
	}
	g := gateOf(o.Method)
	if g.server != "" && enabled(o.Session.ServerCapabilities, g.server) {
		o.Report("/error/code", "%s failed with MethodNotFound although the server advertised %s", o.Method, g.server)
	}
}

// tokenLegend: semantic token data uses only the token types and
// modifiers of the legend the server advertised.
type tokenLegend struct{}

func (tokenLegend) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-CAP-007", Title: "Semantic tokens stay inside the advertised legend",
		Severity: engine.SeverityError, Versions: both, Section: "textDocument_semanticTokens",
		Requirements: reqs("textDocument_semanticTokens/MUST-003"),
	}
}

var tokenMethods = []string{"textDocument/semanticTokens/full", "textDocument/semanticTokens/range"}

func (tokenLegend) Check(o *engine.Observation) {
	m := o.Message
	if o.Request == nil || o.From != engine.Server || m.Result == nil || !slices.Contains(tokenMethods, o.Method) {
		return
	}
	tokens, ok := decode[struct {
		Data []uint32 `json:"data"`
	}](m.Result)
	if !ok {
		return
	}
	caps := o.Session.ServerCapabilities
	types := len(stringList(caps, "semanticTokensProvider.legend.tokenTypes"))
	mods := len(stringList(caps, "semanticTokensProvider.legend.tokenModifiers"))
	for i := 0; i+4 < len(tokens.Data); i += 5 {
		token := i / 5
		if t := int(tokens.Data[i+3]); t >= types {
			o.Report("/result/data/"+itoa(i+3), "token %d has type %d but the legend has %d token types", token, t, types)
			return
		}
		if bits := tokens.Data[i+4]; mods < 32 && bits>>mods != 0 {
			o.Report("/result/data/"+itoa(i+4), "token %d sets modifier bits %b beyond the legend's %d modifiers", token, bits, mods)
			return
		}
	}
}

// listedCommands: the commands a server hands out in code actions are
// ones it handles through workspace/executeCommand.
type listedCommands struct{}

func (listedCommands) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-CAP-008", Title: "Code action commands are listed in executeCommandProvider",
		Severity: engine.SeverityWarning, Versions: both, Section: "textDocument_codeAction",
		Requirements: reqs("textDocument_codeAction/SHOULD-001"),
	}
}

type commandish struct {
	// Command is a string on a Command and an object on a CodeAction.
	Command any `json:"command"`
}

func (listedCommands) Check(o *engine.Observation) {
	m := o.Message
	if o.Request == nil || o.From != engine.Server || m.Result == nil {
		return
	}
	var actions []commandish
	switch o.Method {
	case "textDocument/codeAction":
		actions, _ = decode[[]commandish](m.Result)
	case "codeAction/resolve":
		a, ok := decode[commandish](m.Result)
		if ok {
			actions = []commandish{a}
		}
	default:
		return
	}
	listed := stringList(o.Session.ServerCapabilities, "executeCommandProvider.commands")
	for i, a := range actions {
		name, path := commandName(a.Command)
		if name != "" && !slices.Contains(listed, name) {
			p := "/result"
			if o.Method == "textDocument/codeAction" {
				p += "/" + itoa(i)
			}
			o.Report(p+path, "command %q is not in executeCommandProvider.commands", name)
		}
	}
}

// commandName returns the command id of a Command (a string member) or of
// a CodeAction's command (an object member), and its path.
func commandName(v any) (name, path string) {
	switch c := v.(type) {
	case string:
		return c, "/command"
	case map[string]any:
		s, _ := c["command"].(string)
		return s, "/command/command"
	}
	return "", ""
}
