package lab

import (
	"testing"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// TestExtractDeletesTheLastLineToTheEnd: a let on a last line with no
// line break is deleted to the end of the document, not to a line after
// it that does not exist. lspdev fuzz found this.
func TestExtractDeletesTheLastLineToTheEnd(t *testing.T) {
	d := document.New("file:///w/a.lab", "lab", 1, "let a = 1\nx\nlet 𝄞 = 2", document.UTF16)
	a := extractAction(d, document.UTF16)
	edit, ok := a.Edit.DocumentChanges[2].Value.(lsp317.TextDocumentEdit)
	if !ok || len(edit.Edits) != 2 {
		t.Fatalf("deletes %+v", a.Edit.DocumentChanges[2].Value)
	}
	want := []lsp317.Range{
		{Start: lsp317.Position{Line: 0}, End: lsp317.Position{Line: 1}},
		{Start: lsp317.Position{Line: 2}, End: lsp317.Position{Line: 2, Character: 10}},
	}
	for i, e := range edit.Edits {
		te, isEdit := e.Value.(lsp317.TextEdit)
		if !isEdit || te.Range != want[i] {
			t.Errorf("delete %d: %+v, want %+v", i, e.Value, want[i])
		}
	}
}
