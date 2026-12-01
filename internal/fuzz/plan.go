package fuzz

import (
	"github.com/phillarmonic/lspdev/internal/document"
)

// message is one thing a session sends for an operation.
type message struct {
	params map[string]any
	method string
	// op is the operation's index in the session.
	op     int
	count  int
	notify bool
	cancel bool
	// storm sends count copies at once and cancels every other one.
	storm bool
}

// planner turns operations into the messages they send, keeping its own
// copy of every open document so it can clamp offsets and count versions.
// Operations that make no sense at this point, such as a change to a
// closed document, send nothing.
type planner struct {
	supports func(method string) bool
	texts    map[string]string
	versions map[string]int32
	enc      document.Encoding
	// base is the workspace root URI documents live under.
	base string
	lang string
}

func newPlanner(base, lang string, enc document.Encoding, supports func(string) bool) *planner {
	return &planner{base: base, lang: lang, enc: enc, supports: supports, texts: map[string]string{}, versions: map[string]int32{}}
}

func (p *planner) uri(doc string) string { return p.base + "/" + doc }

func (p *planner) plan(i int, op Op) []message {
	text, open := p.texts[op.Doc]
	switch op.Kind {
	case Open:
		if open {
			return nil
		}
		p.texts[op.Doc], p.versions[op.Doc] = op.Text, 1
		return []message{{op: i, notify: true, method: "textDocument/didOpen", params: map[string]any{
			"textDocument": map[string]any{"uri": p.uri(op.Doc), "languageId": p.lang, "version": 1, "text": op.Text},
		}}}
	case Close:
		if !open {
			return nil
		}
		delete(p.texts, op.Doc)
		delete(p.versions, op.Doc)
		return []message{{op: i, notify: true, method: "textDocument/didClose", params: map[string]any{
			"textDocument": map[string]any{"uri": p.uri(op.Doc)},
		}}}
	case Change:
		if !open {
			return nil
		}
		start, end := byteOffset(text, op.Start), byteOffset(text, max(op.End, op.Start))
		t := document.NewText(text)
		from, _ := t.Position(start, p.enc)
		to, _ := t.Position(end, p.enc)
		p.texts[op.Doc] = text[:start] + op.Text + text[end:]
		p.versions[op.Doc]++
		return []message{{op: i, notify: true, method: "textDocument/didChange", params: map[string]any{
			"textDocument":   map[string]any{"uri": p.uri(op.Doc), "version": p.versions[op.Doc]},
			"contentChanges": []any{map[string]any{"range": rng(from, to), "text": op.Text}},
		}}}
	case Request, Storm:
		if !open || !p.supports(op.Method) {
			return nil
		}
		pos := document.Position{Line: op.Line, Character: op.Character}
		if !op.Stale {
			pos, _ = document.NewText(text).Position(byteOffset(text, op.Start), p.enc)
		}
		return []message{{
			op: i, method: op.Method, params: p.params(op.Method, op.Doc, pos),
			cancel: op.Cancel, storm: op.Kind == Storm, count: op.Count,
		}}
	}
	return nil
}

func (p *planner) params(method, doc string, at document.Position) map[string]any {
	td := map[string]any{"uri": p.uri(doc)}
	switch method {
	case "textDocument/documentSymbol", "textDocument/foldingRange", "textDocument/semanticTokens/full", "textDocument/diagnostic":
		return map[string]any{"textDocument": td}
	case "textDocument/formatting":
		return map[string]any{"textDocument": td, "options": map[string]any{"tabSize": 4, "insertSpaces": true}}
	case "textDocument/codeAction":
		return map[string]any{"textDocument": td, "range": rng(at, at), "context": map[string]any{"diagnostics": []any{}}}
	case "textDocument/references":
		return map[string]any{"textDocument": td, "position": pos(at), "context": map[string]any{"includeDeclaration": true}}
	}
	return map[string]any{"textDocument": td, "position": pos(at)}
}

func pos(p document.Position) map[string]any {
	return map[string]any{"line": p.Line, "character": p.Character}
}

func rng(from, to document.Position) map[string]any {
	return map[string]any{"start": pos(from), "end": pos(to)}
}

// byteOffset is the byte offset of rune n of s, clamped to its end.
func byteOffset(s string, n int) int {
	if n <= 0 {
		return 0
	}
	i := 0
	for off := range s {
		if i == n {
			return off
		}
		i++
	}
	return len(s)
}
