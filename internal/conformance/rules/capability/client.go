package capability

import (
	"slices"
	"strconv"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// The client-feature rules cite initialize/SHOULD-006: a missing client
// capability is the absence of that capability, so a server that uses the
// feature anyway is using something the client never offered.
var absentMeansNo = reqs("initialize/SHOULD-006")

func itoa(i int) string { return strconv.Itoa(i) }

// clientFeatures: the server sends a request that depends on a client
// capability only when the client advertised it.
type clientFeatures struct{}

func (clientFeatures) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-CAP-002", Title: "Server requests use only client features the client offered",
		Severity: engine.SeverityWarning, Versions: both, Section: "initialize",
		Requirements: absentMeansNo,
	}
}

// ungated are server requests whose client capability describes optional
// extras rather than support for the request itself.
var ungated = []string{"window/showMessageRequest", "client/registerCapability", "client/unregisterCapability"}

func (clientFeatures) Check(o *engine.Observation) {
	m := o.Message
	if o.From != engine.Server || m == nil || m.Kind() != jsonrpc.KindRequest || slices.Contains(ungated, m.Method) {
		return
	}
	g := gateOf(m.Method)
	if g.client != "" && !enabled(o.Session.ClientCapabilities, g.client) {
		o.Report("/method", "the server sent %s but the client did not advertise %s", m.Method, g.client)
	}
}

// dynamicRegistration: the server registers a capability dynamically
// only when the client set dynamicRegistration for it.
type dynamicRegistration struct{}

func (dynamicRegistration) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-CAP-003", Title: "Dynamic registration only where the client allows it",
		Severity: engine.SeverityWarning, Versions: both, Section: "initialize",
		Requirements: absentMeansNo,
	}
}

func (dynamicRegistration) Check(o *engine.Observation) {
	m := o.Message
	if o.From != engine.Server || m == nil || m.Method != "client/registerCapability" {
		return
	}
	p, ok := decode[struct {
		Registrations []struct {
			Method string `json:"method"`
		} `json:"registrations"`
	}](m.Params)
	if !ok {
		return
	}
	for i, r := range p.Registrations {
		g := gateOf(r.Method)
		if g.client == "" {
			continue
		}
		if path := g.client + ".dynamicRegistration"; !enabled(o.Session.ClientCapabilities, path) {
			o.Report("/params/registrations/"+itoa(i)+"/method", "the server registered %s dynamically but the client did not set %s", r.Method, path)
		}
	}
}

// snippets: completion items are snippets only when the client supports
// snippets.
type snippets struct{}

func (snippets) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-CAP-004", Title: "Snippets only for clients with snippetSupport",
		Severity: engine.SeverityWarning, Versions: both, Section: "initialize",
		Requirements: absentMeansNo,
	}
}

const snippetFormat = 2 // InsertTextFormat.Snippet

type item struct {
	InsertTextFormat int `json:"insertTextFormat"`
}

func (snippets) Check(o *engine.Observation) {
	m := o.Message
	if o.Request == nil || o.From != engine.Server || m.Result == nil ||
		enabled(o.Session.ClientCapabilities, "textDocument.completion.completionItem.snippetSupport") {
		return
	}
	switch o.Method {
	case "textDocument/completion":
		if list, ok := decode[struct {
			ItemDefaults *item  `json:"itemDefaults"`
			Items        []item `json:"items"`
		}](m.Result); ok {
			if list.ItemDefaults != nil && list.ItemDefaults.InsertTextFormat == snippetFormat {
				o.Report("/result/itemDefaults/insertTextFormat", "the item defaults make every item a snippet but the client has no snippetSupport")
				return
			}
			reportSnippets(o, "/result/items/", list.Items)
		} else if items, ok := decode[[]item](m.Result); ok {
			reportSnippets(o, "/result/", items)
		}
	case "completionItem/resolve":
		if it, ok := decode[item](m.Result); ok && it.InsertTextFormat == snippetFormat {
			o.Report("/result/insertTextFormat", "the resolved item is a snippet but the client has no snippetSupport")
		}
	}
}

// reportSnippets reports the first snippet item, once per response.
func reportSnippets(o *engine.Observation, base string, items []item) {
	for i, it := range items {
		if it.InsertTextFormat == snippetFormat {
			o.Report(base+itoa(i)+"/insertTextFormat", "completion item %d is a snippet but the client has no snippetSupport", i)
			return
		}
	}
}

// hoverFormat: hover content is Markdown only when the client listed
// Markdown in hover.contentFormat.
type hoverFormat struct{}

func (hoverFormat) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-CAP-005", Title: "Markdown hover only for clients that accept Markdown",
		Severity: engine.SeverityWarning, Versions: both, Section: "initialize",
		Requirements: absentMeansNo,
	}
}

func (hoverFormat) Check(o *engine.Observation) {
	m := o.Message
	if o.Request == nil || o.From != engine.Server || o.Method != "textDocument/hover" || m.Result == nil {
		return
	}
	h, ok := decode[struct {
		Contents struct {
			Kind string `json:"kind"`
		} `json:"contents"`
	}](m.Result)
	if ok && h.Contents.Kind == "markdown" &&
		!slices.Contains(stringList(o.Session.ClientCapabilities, "textDocument.hover.contentFormat"), "markdown") {
		o.Report("/result/contents/kind", "the hover is Markdown but the client's hover.contentFormat does not list markdown")
	}
}

// positionEncoding: the server picks a position encoding the client
// offered, or UTF-16 when the client offered none.
type positionEncoding struct{}

func (positionEncoding) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-CAP-006", Title: "The position encoding is one the client offered",
		Severity: engine.SeverityError, Versions: both, Section: "serverCapabilities",
	}
}

func (positionEncoding) Check(o *engine.Observation) {
	m := o.Message
	if o.Request == nil || o.From != engine.Server || o.Method != "initialize" || m.Result == nil {
		return
	}
	r, ok := decode[struct {
		Capabilities struct {
			PositionEncoding string `json:"positionEncoding"`
		} `json:"capabilities"`
	}](m.Result)
	if !ok || r.Capabilities.PositionEncoding == "" {
		return
	}
	offered := stringList(o.Session.ClientCapabilities, "general.positionEncodings")
	if len(offered) == 0 {
		offered = []string{"utf-16"}
	}
	if !slices.Contains(offered, r.Capabilities.PositionEncoding) {
		o.Report("/result/capabilities/positionEncoding", "the server picked %s but the client offered %v", r.Capabilities.PositionEncoding, offered)
	}
}
