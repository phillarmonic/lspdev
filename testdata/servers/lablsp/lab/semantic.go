package lab

import (
	"context"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// semanticTokens encodes every token in the relative five-integer form,
// with columns and lengths in the negotiated encoding.
func (s *server) semanticTokens(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.SemanticTokensParams](m)
	if err != nil {
		return nil, err
	}
	d, a, err := s.doc(string(p.TextDocument.URI))
	if err != nil {
		return nil, err
	}
	enc := s.encoding()
	data := []uint32{}
	var prevLine, prevChar uint32
	for _, t := range a.tokens {
		r := wireRange(d.Text(), t.start, t.end, enc)
		var mods uint32
		if t.decl {
			mods = 1
		}
		deltaChar := r.Start.Character
		if r.Start.Line == prevLine {
			deltaChar -= prevChar
		}
		data = append(data, r.Start.Line-prevLine, deltaChar, r.End.Character-r.Start.Character, tokenType(t.kind), mods)
		prevLine, prevChar = r.Start.Line, r.Start.Character
	}
	return lsp317.SemanticTokens{Data: data}, nil
}

func tokenType(k tokenKind) uint32 {
	switch k {
	case tokKeyword:
		return 1
	case tokNumber:
		return 2
	case tokComment:
		return 3
	}
	return 0
}
