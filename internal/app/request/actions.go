package request

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/diagstore"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
	"github.com/phillarmonic/lspdev/internal/unidiff"
)

// settleCap bounds the wait for diagnostics before asking for actions. A
// server that never publishes still gets asked, with no diagnostics.
const settleCap = 2 * time.Second

// ActionsOptions tune the actions command.
type ActionsOptions struct {
	// Apply picks the action to apply: its 1-based index or exact title.
	Apply string
	// Kinds fill CodeActionContext.only.
	Kinds []string
	Quiet time.Duration
	// Diff renders a unified diff of every changed file.
	Diff bool
}

// Action is one code action or command the server offered.
type Action struct {
	value     any    // lsp318.CodeAction or lsp318.Command
	Title     string `json:"title"`
	Kind      string `json:"kind,omitzero"`
	Command   string `json:"command,omitzero"`
	Disabled  string `json:"disabled,omitzero"`
	Index     int    `json:"index"`
	Preferred bool   `json:"preferred,omitzero"`
	HasEdit   bool   `json:"hasEdit"`
}

// Applied is what applying an action did.
type Applied struct {
	Edit     *client.AppliedEdit `json:"edit,omitzero"`
	Title    string              `json:"title"`
	Command  string              `json:"command,omitzero"`
	Changes  []FileChange        `json:"changes"`
	Index    int                 `json:"index"`
	Resolved bool                `json:"resolved"`
}

// FileChange is one file an applied action changed, in lspdev's copy of
// the workspace. Nothing is written to disk.
type FileChange struct {
	Path   string `json:"path"`
	URI    string `json:"uri"`
	Diff   string `json:"diff,omitzero"`
	Before string `json:"-"`
	After  string `json:"-"`
}

// ActionsResult is what the actions command prints.
type ActionsResult struct {
	Applied *Applied `json:"applied,omitzero"`
	Actions []Action `json:"actions"`
}

// Actions opens doc, waits briefly for its diagnostics, asks for the code
// actions at loc with the overlapping diagnostics as context, and applies
// one when opts.Apply is set.
func Actions(ctx context.Context, c *client.Client, doc *Doc, loc Location, opts ActionsOptions) (*ActionsResult, error) {
	if err := doc.Open(ctx, c); err != nil {
		return nil, err
	}
	settleCtx, cancel := context.WithTimeout(ctx, settleCap+opts.Quiet)
	one := int32(1)
	entry, err := c.SettleDiagnostics(settleCtx, diagstore.SettleOptions{URI: doc.URI, Version: &one, Quiet: opts.Quiet})
	cancel()
	if _, ok := errors.AsType[*diagstore.NotSettledError](err); ok && ctx.Err() == nil {
		err = nil // ask anyway, with whatever arrived
	}
	if err != nil {
		return nil, session.Classify(err, c.Link().Process())
	}
	r, err := doc.Range(loc, c.Encoding())
	if err != nil {
		return nil, err
	}
	params := lsp318.CodeActionParams{
		TextDocument: lsp318.TextDocumentIdentifier{URI: protocol.DocumentURI(doc.URI)},
		Range:        wireRange(r),
		Context:      lsp318.CodeActionContext{Diagnostics: overlapping(entry.Diagnostics, r)},
	}
	for _, k := range opts.Kinds {
		params.Context.Only = append(params.Context.Only, lsp318.CodeActionKind(k))
	}
	res, err := c.Request[protocol.Nullable[[]lsp318.TextDocumentCodeActionResult]](ctx, "textDocument/codeAction", params)
	if err != nil {
		return nil, session.Classify(err, c.Link().Process())
	}
	items, _ := res.Get()
	out := &ActionsResult{Actions: make([]Action, 0, len(items))}
	for i, item := range items {
		out.Actions = append(out.Actions, describe(i+1, item.Value))
	}
	if opts.Apply == "" {
		return out, nil
	}
	pick, err := choose(out.Actions, opts.Apply)
	if err != nil {
		return nil, err
	}
	if out.Applied, err = apply(ctx, c, pick); err != nil {
		return nil, err
	}
	after, _ := c.Content(doc.URI)
	if after != doc.Text {
		ch := FileChange{Path: doc.Path, URI: doc.URI, Before: doc.Text, After: after}
		if opts.Diff {
			ch.Diff = unidiff.Diff("a/"+doc.Path, "b/"+doc.Path, doc.Text, after)
		}
		out.Applied.Changes = append(out.Applied.Changes, ch)
	}
	return out, nil
}

func describe(index int, v any) Action {
	a := Action{Index: index, value: v}
	switch x := v.(type) {
	case lsp318.CodeAction:
		a.Title, a.HasEdit = x.Title, x.Edit != nil
		if x.Kind != nil {
			a.Kind = string(*x.Kind)
		}
		if x.Command != nil {
			a.Command = x.Command.Command
		}
		a.Preferred = x.IsPreferred != nil && *x.IsPreferred
		if x.Disabled != nil {
			a.Disabled = x.Disabled.Reason
		}
	case lsp318.Command:
		a.Title, a.Command = x.Title, x.Command
	}
	return a
}

func choose(actions []Action, want string) (Action, error) {
	if n, err := strconv.Atoi(want); err == nil {
		if n < 1 || n > len(actions) {
			return Action{}, errclass.Usage{Msg: fmt.Sprintf("--apply %d: the server offered %d actions", n, len(actions))}
		}
		return actions[n-1], nil
	}
	i := slices.IndexFunc(actions, func(a Action) bool { return a.Title == want })
	if i < 0 {
		titles := make([]string, len(actions))
		for j, a := range actions {
			titles[j] = strconv.Quote(a.Title)
		}
		return Action{}, errclass.Usage{Msg: fmt.Sprintf("--apply %q matches no action; offered: %s", want, strings.Join(titles, ", "))}
	}
	return actions[i], nil
}

// apply resolves a code action when it needs it, applies its edit, then
// runs its command, as an editor does.
func apply(ctx context.Context, c *client.Client, a Action) (*Applied, error) {
	if a.Disabled != "" {
		return nil, errclass.Usage{Msg: fmt.Sprintf("action %q is disabled: %s", a.Title, a.Disabled)}
	}
	out := &Applied{Index: a.Index, Title: a.Title, Changes: []FileChange{}}
	var command *lsp318.Command
	switch x := a.value.(type) {
	case lsp318.Command:
		command = &x
	case lsp318.CodeAction:
		if x.Edit == nil && len(x.Data) > 0 && resolves(c) {
			resolved, err := c.Request[lsp318.CodeAction](ctx, "codeAction/resolve", x)
			if err != nil {
				return nil, session.Classify(err, c.Link().Process())
			}
			x, out.Resolved = resolved, true
		}
		if x.Edit != nil {
			rec, err := c.ApplyEdit(ctx, x.Title, *x.Edit)
			if err != nil {
				return nil, session.Classify(err, c.Link().Process())
			}
			if !rec.Applied {
				return nil, errclass.Protocol{Err: fmt.Errorf("the edit of %q does not apply: %s", x.Title, rec.FailureReason)}
			}
			out.Edit = &rec
		}
		command = x.Command
	}
	if command != nil {
		out.Command = command.Command
		_, err := c.Request[jsontext.Value](ctx, "workspace/executeCommand", lsp318.ExecuteCommandParams{Command: command.Command, Arguments: command.Arguments})
		if err != nil {
			return nil, session.Classify(err, c.Link().Process())
		}
	}
	return out, nil
}

// resolves reports whether the server advertised codeAction/resolve.
func resolves(c *client.Client) bool {
	res := c.InitializeResult()
	if res == nil {
		return false
	}
	o, ok := res.Capabilities.CodeActionProvider.Value.(lsp318.CodeActionOptions)
	return ok && o.ResolveProvider != nil && *o.ResolveProvider
}

// overlapping keeps the diagnostics whose range touches r.
func overlapping(diags []lsp318.Diagnostic, r document.Range) []lsp318.Diagnostic {
	out := []lsp318.Diagnostic{}
	for _, d := range diags {
		start := document.Position{Line: d.Range.Start.Line, Character: d.Range.Start.Character}
		end := document.Position{Line: d.Range.End.Line, Character: d.Range.End.Character}
		if !end.Less(r.Start) && !r.End.Less(start) {
			out = append(out, d)
		}
	}
	return out
}
