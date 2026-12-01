package probe

import (
	"encoding/json/jsontext"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/document"
)

// Probe is one request to send.
type Probe struct {
	// Params are the request params, built from plain maps and lists so
	// they carry exactly the members the metaModel names.
	Params any
	Method string
	// URI is the document the probe is about; empty for a workspace probe.
	URI string
	// Sample is the kind of sample position, when there is one.
	Sample string
}

// Doc is one open document to probe.
type Doc struct {
	Text *document.Text
	URI  string
	// Diagnostics are the ranges the server reported, for code action
	// context. Each is a Diagnostic decoded into plain maps.
	Diagnostics []map[string]any
	Samples     []Sample
}

// Planner turns one server's capabilities into probes.
type Planner struct {
	caps       capabilities
	advertised map[string]string // method -> capability
	enc        document.Encoding
	gates      []gate
}

// NewPlanner plans for a server that answered initialize with caps
// (the ServerCapabilities object), judged as version, using positions
// counted in enc.
func NewPlanner(caps jsontext.Value, version string, enc document.Encoding) (*Planner, error) {
	gs, err := gates(version)
	if err != nil {
		return nil, err
	}
	p := &Planner{caps: decodeCapabilities(caps), gates: gs, enc: enc, advertised: map[string]string{}}
	for _, g := range gs {
		if p.caps.enabled(g.capability) {
			p.advertised[g.method] = g.capability
		}
	}
	return p, nil
}

// Advertises reports whether the server's capabilities advertise method.
func (p *Planner) Advertises(method string) bool {
	_, ok := p.advertised[method]
	return ok
}

// SaveIncludesText reports whether didSave should carry the text.
func (p *Planner) SaveIncludesText() bool { return p.caps.enabled("textDocumentSync.save.includeText") }

// Commands lists the commands executeCommandProvider names.
func (p *Planner) Commands() []string { return p.caps.strings("executeCommandProvider.commands") }

// positional are the methods asked about one position, with the params
// each adds to {textDocument, position}.
var positional = []struct {
	extra       map[string]any
	method      string
	identifiers bool // only at identifiers and markers
}{
	{method: "textDocument/hover"},
	{method: "textDocument/completion", extra: map[string]any{"context": map[string]any{"triggerKind": 1}}},
	{method: "textDocument/signatureHelp", extra: map[string]any{"context": map[string]any{"triggerKind": 1, "isRetrigger": false}}},
	{method: "textDocument/definition"},
	{method: "textDocument/declaration"},
	{method: "textDocument/typeDefinition"},
	{method: "textDocument/implementation"},
	{method: "textDocument/references", extra: map[string]any{"context": map[string]any{"includeDeclaration": true}}},
	{method: "textDocument/documentHighlight"},
	{method: "textDocument/linkedEditingRange"},
	{method: "textDocument/moniker"},
	{method: "textDocument/prepareCallHierarchy"},
	{method: "textDocument/prepareTypeHierarchy"},
	{method: "textDocument/inlineCompletion", extra: map[string]any{"context": map[string]any{"triggerKind": 1}}},
	{method: "textDocument/prepareRename"},
	{method: "textDocument/rename", extra: map[string]any{"newName": "lspdev_renamed"}, identifiers: true},
}

var formatting = map[string]any{"tabSize": 4, "insertSpaces": true}

// Document plans the probes for one open document: each positional
// method at each sample, then the whole-document methods, with code
// actions last.
func (p *Planner) Document(d Doc) []Probe {
	var out []Probe
	td := map[string]any{"uri": d.URI}
	add := func(method, sample string, params map[string]any) {
		if p.Advertises(method) {
			params["textDocument"] = td
			out = append(out, Probe{Method: method, URI: d.URI, Sample: sample, Params: params})
		}
	}
	for _, m := range positional {
		for _, s := range d.Samples {
			if m.identifiers && s.Kind != "identifier" && !strings.HasPrefix(s.Kind, "marker:") {
				continue
			}
			params := map[string]any{"position": position(s.Pos)}
			maps.Copy(params, m.extra)
			add(m.method, s.Kind, params)
		}
	}
	end, _ := d.Text.Position(len(d.Text.String()), p.enc)
	whole := rangeOf(document.Range{End: end})
	positions := make([]any, len(d.Samples))
	for i, s := range d.Samples {
		positions[i] = position(s.Pos)
	}
	add("textDocument/documentSymbol", "", map[string]any{})
	add("textDocument/foldingRange", "", map[string]any{})
	add("textDocument/selectionRange", "", map[string]any{"positions": positions})
	add("textDocument/semanticTokens/full", "", map[string]any{})
	add("textDocument/semanticTokens/range", "", map[string]any{"range": whole})
	add("textDocument/documentLink", "", map[string]any{})
	add("textDocument/documentColor", "", map[string]any{})
	add("textDocument/codeLens", "", map[string]any{})
	add("textDocument/inlayHint", "", map[string]any{"range": whole})
	add("textDocument/inlineValue", "", map[string]any{"range": whole, "context": map[string]any{
		"frameId": 0, "stoppedLocation": rangeOf(document.Range{}),
	}})
	diagnostic := map[string]any{}
	if id := p.caps.str("diagnosticProvider.identifier"); id != "" {
		diagnostic["identifier"] = id
	}
	add("textDocument/diagnostic", "", diagnostic)
	add("textDocument/formatting", "", map[string]any{"options": formatting})
	add("textDocument/rangeFormatting", "", map[string]any{"range": whole, "options": formatting})
	add("textDocument/rangesFormatting", "", map[string]any{"ranges": []any{whole}, "options": formatting})
	if ch := p.caps.str("documentOnTypeFormattingProvider.firstTriggerCharacter"); ch != "" {
		add("textDocument/onTypeFormatting", "end-of-file", map[string]any{"position": position(end), "ch": ch, "options": formatting})
	}
	add("textDocument/willSaveWaitUntil", "", map[string]any{"reason": 1})
	add("textDocument/codeAction", "", map[string]any{"range": whole, "context": map[string]any{
		"diagnostics": anys(d.Diagnostics), "triggerKind": 1,
	}})
	seen := map[string]bool{}
	for _, diag := range d.Diagnostics {
		key := rangeKey(diag["range"])
		if seen[key] || len(seen) == maxDiagnosticActions {
			continue
		}
		seen[key] = true
		add("textDocument/codeAction", "diagnostic", map[string]any{"range": diag["range"], "context": map[string]any{
			"diagnostics": []any{diag}, "triggerKind": 1,
		}})
	}
	return out
}

// maxDiagnosticActions bounds the code action requests one document's
// diagnostics add.
const maxDiagnosticActions = 8

// DollarProbe is the request check sends to see that a server fails a
// $/ request it does not know with MethodNotFound, as the specification
// requires. No LSP version defines it.
const DollarProbe = "$/lspdev/probe"

// Workspace plans the probes that name no document, ending with
// DollarProbe.
func (p *Planner) Workspace() []Probe {
	var out []Probe
	if p.Advertises("workspace/symbol") {
		out = append(out, Probe{Method: "workspace/symbol", Params: map[string]any{"query": ""}})
	}
	if p.Advertises("workspace/diagnostic") {
		params := map[string]any{"previousResultIds": []any{}}
		if id := p.caps.str("diagnosticProvider.identifier"); id != "" {
			params["identifier"] = id
		}
		out = append(out, Probe{Method: "workspace/diagnostic", Params: params})
	}
	return append(out, Probe{Method: DollarProbe, Params: map[string]any{}})
}

func position(p document.Position) map[string]any {
	return map[string]any{"line": p.Line, "character": p.Character}
}

func rangeOf(r document.Range) map[string]any {
	return map[string]any{"start": position(r.Start), "end": position(r.End)}
}

// rangeKey identifies a decoded range; fmt prints map keys sorted.
func rangeKey(v any) string { return fmt.Sprint(v) }

func anys(maps []map[string]any) []any {
	out := make([]any, len(maps))
	for i, m := range maps {
		out[i] = m
	}
	return out
}

// Gated lists the capability-gated methods of the planner's version.
func (p *Planner) gated() []gate { return slices.Clone(p.gates) }

// SyncsChanges reports whether the server wants didChange: its
// textDocumentSync change kind is Full or Incremental.
func (p *Planner) SyncsChanges() bool {
	switch v := p.caps["textDocumentSync"].(type) {
	case float64:
		return v > 0
	case map[string]any:
		kind, _ := v["change"].(float64)
		return kind > 0
	}
	return false
}

// Gate returns the ServerCapabilities path that advertises method, such
// as "hoverProvider", or "" when the method has no gate in this LSP
// version.
func (p *Planner) Gate(method string) string {
	for _, g := range p.gates {
		if g.method == method {
			return g.capability
		}
	}
	return ""
}
