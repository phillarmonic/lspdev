package lab

import (
	"context"
	"strings"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// foldingRange folds every run of two or more consecutive let lines.
func (s *server) foldingRange(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.FoldingRangeParams](m)
	if err != nil {
		return nil, err
	}
	d, _, err := s.doc(string(p.TextDocument.URI))
	if err != nil {
		return nil, err
	}
	return letRuns(d.Text()), nil
}

func letRuns(t *document.Text) []lsp317.FoldingRange {
	out := []lsp317.FoldingRange{}
	start := -1
	flush := func(end int) {
		if start >= 0 && end > start {
			out = append(out, lsp317.FoldingRange{StartLine: uint32(start), EndLine: uint32(end)}) // #nosec G115 -- line numbers of a lab document
		}
		start = -1
	}
	for n := range t.LineCount() {
		if strings.HasPrefix(strings.TrimSpace(t.Line(n)), "let ") {
			if start < 0 {
				start = n
			}
			continue
		}
		flush(n - 1)
	}
	flush(t.LineCount() - 1)
	return out
}
