package probe

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
)

// maxResolves bounds the codeAction/resolve requests one code action
// result adds.
const maxResolves = 8

// FollowUps plans the requests a result makes possible: resolving the
// first completion item, code lens, document link, inlay hint, or
// workspace symbol; resolving code actions that need it; the next step of
// a call or type hierarchy; a color presentation; and a semantic tokens
// delta. A result that does not decode plans nothing: shape rules report
// it.
func (p *Planner) FollowUps(pr Probe, result jsontext.Value) []Probe {
	var v any
	if json.Unmarshal(result, &v) != nil || v == nil {
		return nil
	}
	var out []Probe
	add := func(method string, params any) {
		if p.Advertises(method) || hierarchy[method] && p.Advertises("textDocument/prepareTypeHierarchy") {
			out = append(out, Probe{Method: method, URI: pr.URI, Params: params})
		}
	}
	list, _ := v.([]any)
	first, _ := firstOf(list).(map[string]any)
	td := map[string]any{"uri": pr.URI}
	switch pr.Method {
	case "textDocument/completion":
		if obj, ok := v.(map[string]any); ok {
			items, _ := obj["items"].([]any)
			first, _ = firstOf(items).(map[string]any)
		}
		if first != nil {
			add("completionItem/resolve", first)
		}
	case "textDocument/codeLens":
		if first != nil {
			add("codeLens/resolve", first)
		}
	case "textDocument/documentLink":
		if first != nil {
			add("documentLink/resolve", first)
		}
	case "textDocument/inlayHint":
		if first != nil {
			add("inlayHint/resolve", first)
		}
	case "workspace/symbol":
		if first != nil {
			add("workspaceSymbol/resolve", first)
		}
	case "textDocument/documentColor":
		if first != nil {
			add("textDocument/colorPresentation", map[string]any{"textDocument": td, "color": first["color"], "range": first["range"]})
		}
	case "textDocument/prepareCallHierarchy":
		if first != nil {
			add("callHierarchy/incomingCalls", map[string]any{"item": first})
			add("callHierarchy/outgoingCalls", map[string]any{"item": first})
		}
	case "textDocument/prepareTypeHierarchy":
		if first != nil {
			add("typeHierarchy/supertypes", map[string]any{"item": first})
			add("typeHierarchy/subtypes", map[string]any{"item": first})
		}
	case "textDocument/semanticTokens/full":
		obj, _ := v.(map[string]any)
		if id, ok := obj["resultId"].(string); ok {
			add("textDocument/semanticTokens/full/delta", map[string]any{"textDocument": td, "previousResultId": id})
		}
	case "textDocument/codeAction":
		for _, item := range list {
			if a, ok := item.(map[string]any); ok && NeedsResolve(a) && len(out) < maxResolves {
				add("codeAction/resolve", a)
			}
		}
	}
	return out
}

// hierarchy are the type hierarchy follow-ups, which the metaModel gates
// by no capability of their own: prepareTypeHierarchy's covers them.
var hierarchy = map[string]bool{"typeHierarchy/supertypes": true, "typeHierarchy/subtypes": true}

// IsCodeAction reports whether an item of a codeAction result is a
// CodeAction rather than a bare Command, whose command is a string.
func IsCodeAction(item map[string]any) bool {
	_, bare := item["command"].(string)
	return !bare
}

// NeedsResolve reports whether a code action leaves something for
// codeAction/resolve: it carries data, or has no edit yet.
func NeedsResolve(item map[string]any) bool {
	return IsCodeAction(item) && (item["data"] != nil || item["edit"] == nil)
}

func firstOf(list []any) any {
	if len(list) == 0 {
		return nil
	}
	return list[0]
}
