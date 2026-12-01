// Package semantic holds the semantic invariant rules: results that fit
// their metaModel types but not the documents they describe, such as
// ranges outside the text, overlapping edits, or edits for a version the
// client no longer has. Documents are the client's view, as the engine
// tracks them from didOpen, didChange, and didClose.
package semantic

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/document"
)

var both = []string{"3.17", "3.18"}

func reqs(ids ...string) []string {
	var out []string
	for _, v := range both {
		for _, id := range ids {
			out = append(out, v+"/"+id)
		}
	}
	return out
}

func init() {
	for _, f := range []engine.Factory{
		func() engine.Rule { return rangesInDocument{} },
		func() engine.Rule { return newDiagnosticsTracker(closedDocuments) },
		func() engine.Rule { return newDiagnosticsTracker(diagnosticVersions) },
		func() engine.Rule { return editsDoNotOverlap{} },
		func() engine.Rule { return currentVersions{} },
		func() engine.Rule { return completionEdits{} },
		func() engine.Rule { return symbolSelection{} },
		func() engine.Rule { return hoverRange{} },
		func() engine.Rule { return tokenData{} },
		func() engine.Rule { return foldingLines{} },
	} {
		engine.Default.Register(f)
	}
}

// fromServer returns what a server message carries for these rules: the
// result of a response or the params of a request or notification, its
// JSON pointer, and the URI of the document a request was about.
func fromServer(o *engine.Observation) (v any, path, uri string, ok bool) {
	m := o.Message
	if o.From != engine.Server || m == nil {
		return nil, "", "", false
	}
	raw, path := m.Params, "/params"
	if o.Request != nil {
		raw, path = m.Result, "/result"
		uri = requestURI(o)
	}
	if raw == nil || json.Unmarshal(raw, &v) != nil {
		return nil, "", "", false
	}
	return v, path, uri, true
}

// requestURI is the textDocument.uri of the request a response answers.
func requestURI(o *engine.Observation) string {
	p, _ := decode[struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}](o.Request.Params)
	return p.TextDocument.URI
}

// requestPosition is the position of a request about one.
func requestPosition(o *engine.Observation) (document.Position, bool) {
	p, ok := decode[struct {
		Position *document.Position `json:"position"`
	}](o.Request.Params)
	if !ok || p.Position == nil {
		return document.Position{}, false
	}
	return *p.Position, true
}

func decode[T any](raw jsontext.Value) (T, bool) {
	var v T
	err := json.Unmarshal(raw, &v)
	return v, err == nil
}

// walk calls fn for every value in v with its JSON pointer and the URI of
// the document it belongs to, "" when unknown. A uri or targetUri member,
// a textDocument.uri, or a key of a WorkspaceEdit's changes map sets the
// URI for everything below it.
func walk(v any, path, uri string, fn func(v any, path, uri string)) {
	fn(v, path, uri)
	switch x := v.(type) {
	case map[string]any:
		for _, k := range []string{"uri", "targetUri"} {
			if u, ok := x[k].(string); ok {
				uri = u
			}
		}
		if td, ok := x["textDocument"].(map[string]any); ok {
			if u, ok := td["uri"].(string); ok {
				uri = u
			}
		}
		for _, k := range slices.Sorted(maps.Keys(x)) {
			child := path + "/" + escape(k)
			if changes, ok := x[k].(map[string]any); ok && k == "changes" {
				for _, u := range slices.Sorted(maps.Keys(changes)) {
					walk(changes[u], child+"/"+escape(u), u, fn)
				}
				continue
			}
			if k == "originSelectionRange" {
				walk(x[k], child, "", fn) // about the origin document, not the target
				continue
			}
			walk(x[k], child, uri, fn)
		}
	case []any:
		for i, e := range x {
			walk(e, path+"/"+strconv.Itoa(i), uri, fn)
		}
	}
}

func escape(token string) string {
	return strings.ReplaceAll(strings.ReplaceAll(token, "~", "~0"), "/", "~1")
}

// asPosition reads a {line, character} object.
func asPosition(v any) (document.Position, bool) {
	m, ok := v.(map[string]any)
	if !ok || len(m) != 2 {
		return document.Position{}, false
	}
	line, ok1 := uinteger(m["line"])
	char, ok2 := uinteger(m["character"])
	return document.Position{Line: line, Character: char}, ok1 && ok2
}

// asRange reads a {start, end} object of positions.
func asRange(v any) (document.Range, bool) {
	m, ok := v.(map[string]any)
	if !ok || len(m) != 2 {
		return document.Range{}, false
	}
	start, ok1 := asPosition(m["start"])
	end, ok2 := asPosition(m["end"])
	return document.Range{Start: start, End: end}, ok1 && ok2
}

func uinteger(v any) (uint32, bool) {
	f, ok := v.(float64)
	if !ok || f < 0 || f > 1<<32-1 || f != float64(uint32(f)) {
		return 0, false
	}
	return uint32(f), true
}

// contains reports whether r contains p, ends included.
func contains(r document.Range, p document.Position) bool {
	return !p.Less(r.Start) && !r.End.Less(p)
}

// within reports whether inner lies inside outer.
func within(inner, outer document.Range) bool {
	return contains(outer, inner.Start) && contains(outer, inner.End)
}
