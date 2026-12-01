package request

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"strings"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// Send sends method and returns the raw result. When doc is set, the
// result of locating loc in it is merged under params: textDocument plus
// position for an empty range, or textDocument plus range otherwise.
// Members of params win, so a caller can override any of them.
func Send(ctx context.Context, c *client.Client, method string, params jsontext.Value, doc *Doc, loc *Location) (jsontext.Value, error) {
	var body any
	if params != nil {
		body = params
	}
	if doc != nil && loc != nil {
		base, err := locate(c, doc, *loc)
		if err != nil {
			return nil, err
		}
		if params != nil {
			if base, err = clientprofile.Merge(base, params); err != nil {
				return nil, errclass.Usage{Err: err, Msg: "--params"}
			}
		}
		body = base
	}
	res, err := c.Request[jsontext.Value](ctx, method, body)
	if err != nil {
		return nil, session.Classify(err, c.Link().Process())
	}
	return res, nil
}

func locate(c *client.Client, doc *Doc, loc Location) (jsontext.Value, error) {
	r, err := doc.Range(loc, c.Encoding())
	if err != nil {
		return nil, err
	}
	td := lsp318.TextDocumentIdentifier{URI: protocol.DocumentURI(doc.URI)}
	var v any
	if r.Start == r.End {
		v = lsp318.TextDocumentPositionParams{TextDocument: td, Position: wireRange(r).Start}
	} else {
		v = struct {
			TextDocument lsp318.TextDocumentIdentifier `json:"textDocument"`
			Range        lsp318.Range                  `json:"range"`
		}{td, wireRange(r)}
	}
	b, err := json.Marshal(v)
	return jsontext.Value(b), err
}

// HoverResult is a hover answer.
type HoverResult struct {
	Range *lsp318.Range `json:"range,omitzero"`
	// Text is the contents as plain text: markup is kept as written, and
	// several marked strings are joined with blank lines.
	Text string         `json:"text"`
	Raw  jsontext.Value `json:"raw"`
	// Found is false when the server answered null.
	Found bool `json:"found"`
}

// Hover asks for hover at loc in doc. A result that is not a Hover or
// null is a protocol error.
func Hover(ctx context.Context, c *client.Client, doc *Doc, loc Location) (*HoverResult, error) {
	raw, err := Send(ctx, c, "textDocument/hover", nil, doc, &loc)
	if err != nil {
		return nil, err
	}
	var h protocol.Nullable[lsp318.Hover]
	if err = json.Unmarshal(raw, &h); err != nil {
		return nil, errclass.Protocol{Err: fmt.Errorf("textDocument/hover result is not a Hover: %w", err)}
	}
	out := &HoverResult{Raw: raw}
	hover, ok := h.Get()
	if !ok {
		return out, nil
	}
	out.Found, out.Range = true, hover.Range
	contents, err := json.Marshal(hover.Contents)
	if err != nil {
		return nil, errclass.Protocol{Err: err}
	}
	var v any
	_ = json.Unmarshal(contents, &v)
	out.Text = hoverText(v)
	return out, nil
}

// hoverText flattens MarkupContent, a MarkedString, or a list of them.
func hoverText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case map[string]any:
		s, _ := x["value"].(string)
		if lang, ok := x["language"].(string); ok {
			return "```" + lang + "\n" + s + "\n```"
		}
		return s
	case []any:
		parts := make([]string, 0, len(x))
		for _, e := range x {
			parts = append(parts, hoverText(e))
		}
		return strings.Join(parts, "\n\n")
	}
	return ""
}
