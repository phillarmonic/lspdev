package client

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
)

// StreamOptions say which progress tokens a streamed request carries.
type StreamOptions struct {
	// Partial adds a partialResultToken. Only use it for a method whose
	// partial results are lists, which are concatenated.
	Partial bool
	// WorkDone adds a workDoneToken. Its progress is tracked like any
	// other and listed by Progress.
	WorkDone bool
}

// Streamed is a streamed request's answer.
type Streamed struct {
	// WorkDoneToken is the token the request carried, if any.
	WorkDoneToken string
	// Result is the final result with every partial result before it:
	// the partial lists in arrival order, then the final list.
	Result jsontext.Value
	// Partials counts the partial results that arrived.
	Partials int
}

// RequestStreamed sends a request whose params are a JSON object, adding
// the tokens opts asks for. Partial results are collected as they arrive
// and joined with the final result, which the spec says carries what the
// partials did not.
func (c *Client) RequestStreamed(ctx context.Context, method string, params map[string]any, opts StreamOptions) (Streamed, error) {
	var out Streamed
	if params == nil {
		params = map[string]any{}
	}
	if opts.WorkDone {
		c.mu.Lock()
		c.nextPartial++
		out.WorkDoneToken = "lspdev/work/" + strconv.FormatUint(c.nextPartial, 10)
		c.mu.Unlock()
		params["workDoneToken"] = out.WorkDoneToken
	}
	var parts []any
	done := func() error { return nil }
	if opts.Partial {
		var token any
		tok, finish := c.collectPartials(func(v jsontext.Value) error {
			var list []any
			if err := json.Unmarshal(v, &list); err != nil {
				return fmt.Errorf("%s partial result is not a list: %w", method, err)
			}
			parts = append(parts, list...)
			out.Partials++
			return nil
		})
		token, done = tok.Value, finish
		params["partialResultToken"] = token
	}
	res, err := c.Request[jsontext.Value](ctx, method, params)
	if err = errors.Join(err, done()); err != nil {
		return out, err
	}
	if out.Partials == 0 {
		out.Result = res
		return out, nil
	}
	var final any
	if uerr := json.Unmarshal(res, &final); uerr != nil {
		return out, uerr
	}
	switch f := final.(type) {
	case nil:
	case []any:
		parts = append(parts, f...)
	default:
		return out, fmt.Errorf("%s sent partial results, then a final result that is not a list", method)
	}
	out.Result, err = json.Marshal(parts)
	return out, err
}
