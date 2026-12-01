package lab

import (
	"context"
	json "encoding/json/v2"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
)

// completionData rides in CompletionItem.data so resolve can find the item
// again without server-side caching.
type completionData struct {
	URI  string `json:"uri"`
	Name string `json:"name"`
}

func (s *server) completion(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp317.CompletionParams](m)
	if err != nil {
		return nil, err
	}
	_, a, err := s.doc(string(p.TextDocument.URI))
	if err != nil {
		return nil, err
	}
	items := []lsp317.CompletionItem{{Label: "let", Kind: new(lsp317.CompletionItemKindKeyword)}}
	for _, name := range a.order {
		data, err := json.Marshal(completionData{URI: string(p.TextDocument.URI), Name: name})
		if err != nil {
			return nil, err
		}
		items = append(items, lsp317.CompletionItem{
			Label: name,
			Kind:  new(lsp317.CompletionItemKindVariable),
			Data:  data,
		})
	}
	return lsp317.TextDocumentCompletionResult{Value: lsp317.CompletionList{Items: items}}, nil
}

// completionResolve fills in detail and documentation for a name.
func (s *server) completionResolve(_ context.Context, m *jsonrpc.Message) (any, error) {
	item, err := decode[lsp317.CompletionItem](m)
	if err != nil {
		return nil, err
	}
	if len(item.Data) == 0 {
		return item, nil
	}
	var data completionData
	if derr := json.Unmarshal(item.Data, &data); derr != nil {
		return nil, &jsonrpc.ResponseError{Code: jsonrpc.CodeInvalidParams, Message: "completion item data: " + derr.Error()}
	}
	_, a, err := s.doc(data.URI)
	if err != nil {
		return nil, err
	}
	if def, ok := a.defs[data.Name]; ok {
		item.Detail = new("let " + def.name + " = " + def.expr)
		item.Documentation = lsp317.CompletionItemDocumentation{Value: lsp317.MarkupContent{
			Kind:  lsp317.MarkupKindPlainText,
			Value: def.name + " is defined in " + data.URI,
		}}
	}
	return item, nil
}
