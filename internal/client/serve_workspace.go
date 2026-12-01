package client

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"strings"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
	"github.com/phillarmonic/lspdev/internal/workspace"
)

// configuration answers each item from Config.Settings: no section means
// the whole object, and a dotted section walks into it. A section that is
// not there answers null, as an editor with no such setting would.
func (c *Client) configuration(_ context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.ConfigurationParams](m)
	if err != nil {
		return nil, err
	}
	out := make([]jsontext.Value, len(p.Items))
	for i, item := range p.Items {
		section := ""
		if item.Section != nil {
			section = *item.Section
		}
		out[i] = lookup(c.cfg.Settings, section)
	}
	return out, nil
}

func lookup(settings jsontext.Value, section string) jsontext.Value {
	if len(settings) == 0 {
		return jsontext.Value("null")
	}
	if section == "" {
		return settings
	}
	v := settings
	for part := range strings.SplitSeq(section, ".") {
		next, ok := member(v, part)
		if !ok {
			return jsontext.Value("null")
		}
		v = next
	}
	return v
}

// member returns one member of a JSON object.
func member(v jsontext.Value, name string) (jsontext.Value, bool) {
	if v.Kind() != '{' {
		return nil, false
	}
	dec := jsontext.NewDecoder(bytes.NewReader(v))
	if _, err := dec.ReadToken(); err != nil {
		return nil, false
	}
	for dec.PeekKind() != '}' {
		tok, err := dec.ReadToken()
		if err != nil {
			return nil, false
		}
		key := tok.String()
		val, err := dec.ReadValue()
		if err != nil {
			return nil, false
		}
		if key == name {
			return bytes.Clone(val), true
		}
	}
	return nil, false
}

func (c *Client) workspaceFolders(context.Context, *jsonrpc.Message) (any, error) {
	if c.cfg.WorkspaceFolders == nil {
		return protocol.Null{}, nil
	}
	return c.cfg.WorkspaceFolders, nil
}

// AppliedEdit is one workspace/applyEdit the server sent and what came of
// it.
type AppliedEdit struct {
	Edit   lsp318.WorkspaceEdit `json:"edit"`
	Result *workspace.Result    `json:"result,omitzero"`
	Label  string               `json:"label,omitzero"`
	// FailureReason is set when the edit was refused, and Err is why.
	Err           error  `json:"-"`
	FailureReason string `json:"failureReason,omitzero"`
	Applied       bool   `json:"applied"`
}

// applyEdit answers workspace/applyEdit. A refused edit is an answer with
// applied false, not a JSON-RPC error.
func (c *Client) applyEdit(ctx context.Context, m *jsonrpc.Message) (any, error) {
	p, err := decode[lsp318.ApplyWorkspaceEditParams](m)
	if err != nil {
		return nil, err
	}
	label := ""
	if p.Label != nil {
		label = *p.Label
	}
	rec, err := c.ApplyEdit(ctx, label, p.Edit)
	if !rec.Applied {
		return lsp318.ApplyWorkspaceEditResult{Applied: false, FailureReason: &rec.FailureReason}, nil
	}
	if err != nil {
		return nil, err
	}
	return lsp318.ApplyWorkspaceEditResult{Applied: true}, nil
}

// ApplyEdit applies edit to the client's workspace, atomically, and then
// sends didChange with the full new text of every open document it
// touched, as an editor does after applying an edit to its buffers. The
// edit is recorded in AppliedEdits either way. A refused edit returns a
// record with Applied false and the reason, and a nil error; the error is
// for a didChange that could not be sent.
func (c *Client) ApplyEdit(ctx context.Context, label string, edit lsp318.WorkspaceEdit) (AppliedEdit, error) {
	rec := AppliedEdit{Edit: edit, Label: label}
	c.mu.Lock()
	res, applyErr := c.ws.Apply(&edit)
	type changed struct {
		uri, text string
		version   int32
	}
	var open []changed
	if applyErr == nil {
		for _, uri := range res.Changed {
			if v, ok := c.ws.Version(uri); ok {
				text, _ := c.ws.Content(uri)
				open = append(open, changed{uri: uri, text: text, version: v})
			}
		}
	}
	c.mu.Unlock()
	if applyErr != nil {
		rec.FailureReason, rec.Err = applyErr.Error(), applyErr
		c.recordEdit(rec)
		return rec, nil //nolint:nilerr // a refused edit is reported in the record, not as an error
	}
	rec.Applied, rec.Result = true, res
	c.recordEdit(rec)
	for _, d := range open {
		if err := c.sendChange(ctx, d.uri, d.version, []document.Change{{Text: d.text}}); err != nil {
			return rec, err
		}
	}
	return rec, nil
}

func (c *Client) recordEdit(e AppliedEdit) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.edits = append(c.edits, e)
}

// AppliedEdits lists every edit applied through ApplyEdit, including each
// workspace/applyEdit the server sent, in order.
func (c *Client) AppliedEdits() []AppliedEdit {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]AppliedEdit(nil), c.edits...)
}
