package lab

import (
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// Conversions between byte offsets, the document model, and wire types.
// Every column goes through the document model's encoding layer.

func docPos(p lsp317.Position) document.Position {
	return document.Position{Line: p.Line, Character: p.Character}
}

func docRange(r lsp317.Range) document.Range {
	return document.Range{Start: docPos(r.Start), End: docPos(r.End)}
}

func wirePos(p document.Position) lsp317.Position {
	return lsp317.Position{Line: p.Line, Character: p.Character}
}

// wireRange converts the byte span [start, end) of t into a wire range in
// enc. Offsets come from the server's own analysis, so they are valid.
func wireRange(t *document.Text, start, end int, enc document.Encoding) lsp317.Range {
	ps, _ := t.Position(start, enc)
	pe, _ := t.Position(end, enc)
	return lsp317.Range{Start: wirePos(ps), End: wirePos(pe)}
}

// offsetAt is the byte offset of a client position, clamped to the line
// as the spec asks for characters past its end.
func offsetAt(d *document.Document, p lsp317.Position, enc document.Encoding) (int, bool) {
	off, err := d.Text().Offset(docPos(p), enc)
	return off, err == nil
}
