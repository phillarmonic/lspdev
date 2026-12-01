package semantic

import (
	"errors"
	"slices"
	"strconv"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/document"
)

// editsDoNotOverlap: no two edits of one TextEdit array touch the same
// part of the document. The check is the one the workspace applies edits
// with, so inserts at one position stay legal.
type editsDoNotOverlap struct{}

func (editsDoNotOverlap) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SEM-004", Title: "Text edits in one array never overlap",
		Severity: engine.SeverityError, Versions: both, Section: "textEditArray",
		Requirements: reqs("textEditArray/MUST-001"),
	}
}

func (editsDoNotOverlap) Check(o *engine.Observation) {
	v, path, uri, ok := fromServer(o)
	if !ok {
		return
	}
	walk(v, path, uri, func(v any, path, uri string) {
		edits, ok := asTextEdits(v)
		if !ok || uri == "" {
			return
		}
		d, open := o.Session.Document(uri)
		if !open {
			return
		}
		_, err := document.ApplyEdits(d.Text(), edits, o.Session.Encoding)
		if oe, overlap := errors.AsType[*document.OverlapError](err); overlap {
			o.ReportURI(uri, path+"/"+strconv.Itoa(oe.IndexB), "edit %d (%s) overlaps edit %d (%s)", oe.IndexB, oe.Second, oe.IndexA, oe.First)
		}
	})
}

// asTextEdits reads a non-empty array of {range, newText} objects.
func asTextEdits(v any) ([]document.TextEdit, bool) {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil, false
	}
	out := make([]document.TextEdit, len(list))
	for i, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			return nil, false
		}
		r, okRange := asRange(m["range"])
		text, okText := m["newText"].(string)
		if !okRange || !okText {
			return nil, false
		}
		out[i] = document.TextEdit{Range: r, NewText: text}
	}
	return out, true
}

// currentVersions: a versioned TextDocumentEdit names the version the
// client has. A stale version makes the client refuse the whole edit.
type currentVersions struct{}

func (currentVersions) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SEM-005", Title: "Versioned edits name the document's current version",
		Severity: engine.SeverityError, Versions: both, Section: "textDocumentEdit",
	}
}

func (currentVersions) Check(o *engine.Observation) {
	v, path, uri, ok := fromServer(o)
	if !ok {
		return
	}
	walk(v, path, uri, func(v any, path, _ string) {
		m, ok := v.(map[string]any)
		if !ok || m["edits"] == nil {
			return
		}
		td, _ := m["textDocument"].(map[string]any)
		target, _ := td["uri"].(string)
		version, ok := td["version"].(float64)
		if !ok {
			return // unversioned: null or absent
		}
		d, open := o.Session.Document(target)
		if !open || int32(version) == d.Version || recentVersion(o, target, int32(version)) {
			return
		}
		o.ReportURI(target, path+"/textDocument/version", "the edit is for %s version %v but the client has version %d", target, version, d.Version)
	})
}

// recentVersion accepts an edit for a version the client moved past
// while the server was answering. For a response, that is any version
// the document has had since the request was sent: the server may have
// read later changes before it answered. A message the server sends on
// its own, such as workspace/applyEdit, may be for any recent version,
// since lspdev cannot know which change the server had read.
func recentVersion(o *engine.Observation, uri string, version int32) bool {
	return slices.ContainsFunc(o.Session.Earlier(uri), func(e engine.Snapshot) bool {
		return e.Version == version && (o.Request == nil || e.Until > o.RequestSeq)
	})
}

// completionEdits: a completion item's edit ranges, and the list's
// default edit range, are single-line ranges that contain the position
// completion was requested at.
type completionEdits struct{}

func (completionEdits) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SEM-006", Title: "Completion edits are on one line and contain the request position",
		Severity: engine.SeverityError, Versions: both, Section: "textDocument_completion",
		Requirements: reqs("textDocument_completion/MUST-001", "textDocument_completion/MUST-002"),
	}
}

func (completionEdits) Check(o *engine.Observation) {
	if o.Method != "textDocument/completion" || o.Request == nil || o.From != engine.Server {
		return
	}
	pos, ok := requestPosition(o)
	if !ok {
		return
	}
	v, path, _, ok := fromServer(o)
	if !ok {
		return
	}
	check := func(r document.Range, at string) {
		switch {
		case r.Start.Line != r.End.Line:
			o.Report(at, "the completion edit range %s spans more than one line", r)
		case !contains(r, pos):
			o.Report(at, "the completion edit range %s does not contain the request position %s", r, pos)
		}
	}
	// editRange checks a Range, or an {insert, replace} pair of them.
	editRange := func(v any, at string) {
		if r, ok := asRange(v); ok {
			check(r, at)
			return
		}
		if m, ok := v.(map[string]any); ok {
			for _, k := range []string{"insert", "replace"} {
				if r, ok := asRange(m[k]); ok {
					check(r, at+"/"+k)
				}
			}
		}
	}
	items, _ := v.([]any)
	if list, ok := v.(map[string]any); ok {
		items, _ = list["items"].([]any)
		if defaults, ok := list["itemDefaults"].(map[string]any); ok {
			editRange(defaults["editRange"], path+"/itemDefaults/editRange")
		}
		path += "/items"
	}
	for i, it := range items {
		m, _ := it.(map[string]any)
		te, ok := m["textEdit"].(map[string]any)
		if !ok {
			continue
		}
		at := path + "/" + strconv.Itoa(i) + "/textEdit"
		if r, ok := asRange(te["range"]); ok {
			check(r, at+"/range")
			continue
		}
		editRange(te, at)
	}
}
