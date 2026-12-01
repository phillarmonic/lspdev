package semantic

import (
	"slices"
	"strconv"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
)

// response returns a server response to method, decoded generically.
func response(o *engine.Observation, methods ...string) (any, string, bool) {
	if o.Request == nil || !slices.Contains(methods, o.Method) {
		return nil, "", false
	}
	v, path, _, ok := fromServer(o)
	return v, path, ok
}

// symbolSelection: a DocumentSymbol's selectionRange lies inside its
// range, at every level of nesting.
type symbolSelection struct{}

func (symbolSelection) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SEM-007", Title: "A symbol's selectionRange lies inside its range",
		Severity: engine.SeverityError, Versions: both, Section: "textDocument_documentSymbol",
		Requirements: reqs("textDocument_documentSymbol/MUST-001"),
	}
}

func (symbolSelection) Check(o *engine.Observation) {
	v, path, ok := response(o, "textDocument/documentSymbol")
	if !ok {
		return
	}
	var visit func(list []any, path string)
	visit = func(list []any, path string) {
		for i, s := range list {
			m, _ := s.(map[string]any)
			at := path + "/" + strconv.Itoa(i)
			r, okR := asRange(m["range"])
			sel, okS := asRange(m["selectionRange"])
			if okR && okS && !within(sel, r) {
				o.Report(at+"/selectionRange", "selectionRange %s is not inside range %s", sel, r)
			}
			children, _ := m["children"].([]any)
			visit(children, at+"/children")
		}
	}
	list, _ := v.([]any)
	visit(list, path)
}

// hoverRange: a hover's range contains the hovered position. The
// specification only says what the range is for, so this is advice.
type hoverRange struct{}

func (hoverRange) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SEM-008", Title: "A hover range contains the hovered position",
		Severity: engine.SeverityInfo, Versions: both, Section: "textDocument_hover",
	}
}

func (hoverRange) Check(o *engine.Observation) {
	v, path, ok := response(o, "textDocument/hover")
	if !ok {
		return
	}
	m, _ := v.(map[string]any)
	r, okR := asRange(m["range"])
	pos, okP := requestPosition(o)
	if okR && okP && !contains(r, pos) {
		o.Report(path+"/range", "the hover range %s does not contain the hovered position %s", r, pos)
	}
}

// tokenData: semantic token data is a whole number of five-integer
// tokens, each on a line the document has.
type tokenData struct{}

func (tokenData) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SEM-009", Title: "Semantic token data is well formed",
		Severity: engine.SeverityError, Versions: both, Section: "textDocument_semanticTokens",
	}
}

func (tokenData) Check(o *engine.Observation) {
	v, path, ok := response(o, "textDocument/semanticTokens/full", "textDocument/semanticTokens/range")
	if !ok {
		return
	}
	m, _ := v.(map[string]any)
	data, _ := m["data"].([]any)
	if len(data)%5 != 0 {
		o.Report(path+"/data", "%d integers is not a whole number of five-integer tokens", len(data))
		return
	}
	uri, lines, open := requestLines(o)
	if !open {
		return
	}
	var line uint32
	for i := 0; i < len(data); i += 5 {
		delta, _ := uinteger(data[i])
		line += delta
		if int(line) >= lines {
			o.ReportURI(uri, path+"/data/"+strconv.Itoa(i), "token %d is on line %d but the document has %d lines", i/5, line, lines)
			return
		}
	}
}

// requestLines is the line count of the request's document: the larger
// of its count when the request was sent, which is the text the server
// answered about, and its count now, in case the server had already read
// a later change. It is false when the document is not open.
func requestLines(o *engine.Observation) (uri string, lines int, open bool) {
	uri = requestURI(o)
	d, open := o.Session.Document(uri)
	if !open {
		return uri, 0, false
	}
	lines = d.Text().LineCount()
	if t, ok := o.Session.TextAt(uri, o.RequestSeq); ok {
		lines = max(lines, t.LineCount())
	}
	return uri, lines, true
}

// foldingLines: folding ranges start and end on lines the document has,
// and do not end before they start.
type foldingLines struct{}

func (foldingLines) Meta() engine.Meta {
	return engine.Meta{
		ID: "LSP-SEM-010", Title: "Folding ranges stay inside the document",
		Severity: engine.SeverityError, Versions: both, Section: "textDocument_foldingRange",
		Requirements: reqs("textDocument_foldingRange/MUST-001", "textDocument_foldingRange/MUST-002"),
	}
}

func (foldingLines) Check(o *engine.Observation) {
	v, path, ok := response(o, "textDocument/foldingRange")
	if !ok {
		return
	}
	uri, lines, open := requestLines(o)
	if !open {
		return
	}
	list, _ := v.([]any)
	for i, f := range list {
		m, _ := f.(map[string]any)
		start, okS := uinteger(m["startLine"])
		end, okE := uinteger(m["endLine"])
		at := path + "/" + strconv.Itoa(i)
		switch {
		case !okS || !okE:
		case int(start) >= lines:
			o.ReportURI(uri, at+"/startLine", "startLine %d is past the document's %d lines", start, lines)
		case int(end) >= lines:
			o.ReportURI(uri, at+"/endLine", "endLine %d is past the document's %d lines", end, lines)
		case end < start:
			o.ReportURI(uri, at+"/endLine", "endLine %d is before startLine %d", end, start)
		}
	}
}
