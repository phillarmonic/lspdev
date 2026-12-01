package lab

import (
	"context"
	json "encoding/json/v2"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// fixData rides in CodeAction.data so codeAction/resolve can rebuild the
// edit against the document as it is then.
type fixData struct {
	URI   string   `json:"uri"`
	Names []string `json:"names"`
}

func (s *server) formatting(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.DocumentFormattingParams](m)
	if err != nil {
		return nil, err
	}
	d, _, err := s.doc(string(p.TextDocument.URI))
	if err != nil {
		return nil, err
	}
	enc := s.encoding()
	t := d.Text()
	edits := []lsp317.TextEdit{}
	for n := range t.LineCount() {
		line := t.Line(n)
		want := formatLine(line)
		if want == line {
			continue
		}
		start, _ := t.Offset(document.Position{Line: uint32(n)}, enc)
		edits = append(edits, lsp317.TextEdit{
			Range:   wireRange(t, start, start+len(line), enc),
			NewText: want,
		})
	}
	return edits, nil
}

func (s *server) codeAction(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.CodeActionParams](m)
	if err != nil {
		return nil, err
	}
	d, a, err := s.doc(string(p.TextDocument.URI))
	if err != nil {
		return nil, err
	}
	enc := s.encoding()
	want := func(k lsp317.CodeActionKind) bool {
		return len(p.Context.Only) == 0 || slices.ContainsFunc(p.Context.Only, func(o lsp317.CodeActionKind) bool {
			return o == k || strings.HasPrefix(string(k), string(o)+".")
		})
	}
	out := []lsp317.TextDocumentCodeActionResult{}
	diags := diagnose(d, a, enc)
	if want(lsp317.CodeActionKindQuickFix) {
		for i, t := range a.undefined {
			if !overlaps(diags[i].Range, p.Range) {
				continue
			}
			action, err := s.defineAction(d, "Define "+t.text, lsp317.CodeActionKindQuickFix, []string{t.text})
			if err != nil {
				return nil, err
			}
			action.Diagnostics = []lsp317.Diagnostic{diags[i]}
			action.IsPreferred = new(true)
			out = append(out, lsp317.TextDocumentCodeActionResult{Value: action})
		}
	}
	if len(a.undefined) > 0 && want(lsp317.CodeActionKindSourceFixAll) && s.canApplyEdit() {
		arg, err := json.Marshal(d.URI)
		if err != nil {
			return nil, err
		}
		out = append(out, lsp317.TextDocumentCodeActionResult{Value: lsp317.CodeAction{
			Title:   "Define all undefined names",
			Kind:    new(lsp317.CodeActionKindSourceFixAll),
			Command: &lsp317.Command{Title: "Define all undefined names", Command: commandDefineAll, Arguments: []lsp317.LSPAny{arg}},
		}})
	}
	if len(a.order) > 0 && want(lsp317.CodeActionKindRefactorExtract) && s.canCreateFiles() {
		out = append(out, lsp317.TextDocumentCodeActionResult{Value: extractAction(d, s.encoding())})
	}
	return out, nil
}

// extractFile is where the extract action moves definitions, next to the
// document.
const extractFile = "defs.lab"

// extractAction moves every let line into a new defs.lab beside the
// document: a CreateFile, the new file's text, then the lines deleted
// from the document. It needs documentChanges and resource operations.
// A last line with no line break is deleted to the end of the document,
// since the line after it does not exist.
func extractAction(d *document.Document, enc document.Encoding) lsp317.CodeAction {
	t := d.Text()
	var lets strings.Builder
	var deletes []lsp317.TextEdit
	for n := range t.LineCount() {
		line := t.Line(n)
		if !strings.HasPrefix(strings.TrimSpace(line), "let ") {
			continue
		}
		lets.WriteString(strings.TrimRight(line, "\r\n") + "\n")
		start := lsp317.Position{Line: uint32(n)} // #nosec G115 -- a lab document's line number
		end := lsp317.Position{Line: start.Line + 1}
		if n == t.LineCount()-1 {
			p, err := t.Position(len(t.String()), enc)
			if err == nil {
				end = lsp317.Position{Line: p.Line, Character: p.Character}
			}
		}
		deletes = append(deletes, lsp317.TextEdit{Range: lsp317.Range{Start: start, End: end}})
	}
	target := protocol.DocumentURI(d.URI[:strings.LastIndex(d.URI, "/")+1] + extractFile)
	created := lsp317.TextDocumentEdit{
		TextDocument: lsp317.OptionalVersionedTextDocumentIdentifier{URI: target, Version: protocol.NullOf[int32]()},
		Edits:        []lsp317.TextDocumentEditEdits{{Value: lsp317.TextEdit{NewText: lets.String()}}},
	}
	return lsp317.CodeAction{
		Title: "Move definitions to " + extractFile,
		Kind:  new(lsp317.CodeActionKindRefactorExtract),
		Edit: &lsp317.WorkspaceEdit{DocumentChanges: []lsp317.WorkspaceEditDocumentChanges{
			{Value: lsp317.CreateFile{Kind: "create", URI: target}},
			{Value: created},
			{Value: versioned(d, deletes)},
		}},
	}
}

// defineAction builds a quick fix that defines names. The edit is left for
// codeAction/resolve when the client resolves edits lazily.
func (s *server) defineAction(d *document.Document, title string, kind lsp317.CodeActionKind, names []string) (lsp317.CodeAction, error) {
	data, err := json.Marshal(fixData{URI: d.URI, Names: names})
	if err != nil {
		return lsp317.CodeAction{}, err
	}
	action := lsp317.CodeAction{Title: title, Kind: new(kind), Data: data}
	if !s.lazyCodeActionEdit() {
		edit := s.defineEdit(d, names)
		action.Edit = &edit
	}
	return action, nil
}

// defineEdit inserts "let NAME = 0" lines at the top of the document.
func (s *server) defineEdit(d *document.Document, names []string) lsp317.WorkspaceEdit {
	var b strings.Builder
	for _, n := range names {
		b.WriteString("let " + n + " = 0\n")
	}
	at := lsp317.Range{}
	return s.workspaceEdit(d, []lsp317.TextEdit{{Range: at, NewText: b.String()}})
}

func (s *server) codeActionResolve(_ context.Context, m *jsonrpc.Message) (any, error) {
	action, err := decode[lsp317.CodeAction](m)
	if err != nil {
		return nil, err
	}
	if action.Edit != nil || len(action.Data) == 0 {
		return action, nil
	}
	var data fixData
	if derr := json.Unmarshal(action.Data, &data); derr != nil {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidParams, Message: "code action data: " + derr.Error()}
	}
	d, _, err := s.doc(data.URI)
	if err != nil {
		return nil, err
	}
	edit := s.defineEdit(d, data.Names)
	action.Edit = &edit
	return action, nil
}

// executeCommand runs lab.defineAll by asking the client to apply an edit.
func (s *server) executeCommand(ctx context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.ExecuteCommandParams](m)
	if err != nil {
		return nil, err
	}
	if p.Command != commandDefineAll || len(p.Arguments) != 1 {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidParams, Message: "unknown command or arguments: " + p.Command}
	}
	if !s.canApplyEdit() {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeRequestFailed, Message: "client does not support workspace/applyEdit"}
	}
	var uri string
	if json.Unmarshal(p.Arguments[0], &uri) != nil {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidParams, Message: "argument must be a document URI"}
	}
	d, a, err := s.doc(uri)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, t := range a.undefined {
		if !slices.Contains(names, t.text) {
			names = append(names, t.text)
		}
	}
	if len(names) == 0 {
		return null, nil
	}
	resp, err := s.conn.Call(ctx, "workspace/applyEdit", lsp317.ApplyWorkspaceEditParams{
		Label: new("Define all undefined names"),
		Edit:  s.defineEdit(d, names),
	})
	if err != nil {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeRequestFailed, Message: "workspace/applyEdit: " + err.Error()}
	}
	var res lsp317.ApplyWorkspaceEditResult
	if err := json.Unmarshal(resp.Result, &res); err != nil || !res.Applied {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeRequestFailed, Message: "the client did not apply the edit"}
	}
	return null, nil
}

// overlaps reports whether two ranges share a position; touching counts.
func overlaps(a, b lsp317.Range) bool {
	return !before(a.End, b.Start) && !before(b.End, a.Start)
}

func before(p, q lsp317.Position) bool {
	return p.Line < q.Line || (p.Line == q.Line && p.Character < q.Character)
}
