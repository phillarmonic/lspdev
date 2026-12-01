package ops

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"strings"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

func init() { register("code_action", codeAction) }

// codeAction asks for the code actions over a range, passing the
// document's current diagnostics that touch it, as an editor does. With
// select, the result is the one action picked; with resolve, that action
// as codeAction/resolve completes it; with apply, that action after its
// edit was applied and its command run.
func codeAction(ctx context.Context, env Env, o *schema.CodeActionOp) (Output, error) {
	td, err := textDocument(ctx, env, o.Doc)
	if err != nil {
		return Output{}, err
	}
	r, err := env.Range(o.Doc, o.Range)
	if err != nil {
		return Output{}, err
	}
	actx := map[string]any{"diagnostics": overlapping(env, td["uri"].(string), r), "triggerKind": 1}
	if len(o.Only) > 0 {
		actx["only"] = o.Only
	}
	res, err := send(ctx, env, "textDocument/codeAction", map[string]any{"textDocument": td, "range": rangeOf(r), "context": actx})
	if err != nil || o.Select == nil {
		return Output{Doc: o.Doc, Result: res}, err
	}
	var actions []any
	if uerr := json.Unmarshal(res, &actions); uerr != nil {
		return Output{Doc: o.Doc}, uerr
	}
	picked := selectAction(actions, o.Select)
	if picked == nil {
		return Output{Doc: o.Doc, Result: res}, &Failure{Msg: fmt.Sprintf("no code action matches %s among %d: %s", describeSelect(o.Select), len(actions), titles(actions))}
	}
	if o.Resolve || o.Apply && lazy(env, picked) {
		if picked, err = resolveAction(ctx, env, picked); err != nil {
			return Output{Doc: o.Doc}, err
		}
	}
	if o.Apply {
		if err = applyAction(ctx, env, picked); err != nil {
			return Output{Doc: o.Doc}, err
		}
	}
	b, err := json.Marshal(picked)
	return Output{Doc: o.Doc, Result: b}, err
}

// lazy reports whether an action left its edit for codeAction/resolve to
// fill in: it has neither an edit nor a command, or it carries data, and
// the server resolves actions.
func lazy(env Env, action map[string]any) bool {
	_, edit := action["edit"]
	_, command := action["command"]
	_, data := action["data"]
	return !edit && (data || !command) && require(env, "codeAction/resolve") == nil
}

func resolveAction(ctx context.Context, env Env, action map[string]any) (map[string]any, error) {
	if err := require(env, "codeAction/resolve"); err != nil {
		return nil, err
	}
	raw, err := env.Client().Request[jsontext.Value](ctx, "codeAction/resolve", action)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if uerr := json.Unmarshal(raw, &out); uerr != nil || out == nil {
		return nil, &Failure{Msg: fmt.Sprintf("codeAction/resolve did not answer a code action: %s", raw)}
	}
	return out, nil
}

// overlapping are the document's diagnostics whose range touches r.
func overlapping(env Env, uri string, r document.Range) []any {
	e, ok := env.Client().Diagnostics().Get(uri)
	out := []any{}
	if !ok {
		return out
	}
	for _, d := range e.Diagnostics {
		dr := document.Range{
			Start: document.Position{Line: d.Range.Start.Line, Character: d.Range.Start.Character},
			End:   document.Position{Line: d.Range.End.Line, Character: d.Range.End.Character},
		}
		if dr.End.Less(r.Start) || r.End.Less(dr.Start) {
			continue
		}
		var v any
		if b, err := json.Marshal(d); err == nil && json.Unmarshal(b, &v) == nil {
			out = append(out, v)
		}
	}
	return out
}

// selectAction picks the first action matching every field set. A kind
// matches itself and its sub-kinds: quickfix matches quickfix.import.
func selectAction(actions []any, sel *schema.ActionSelect) map[string]any {
	for _, a := range actions {
		m, _ := a.(map[string]any)
		if m == nil {
			continue
		}
		title, _ := m["title"].(string)
		kind, _ := m["kind"].(string)
		preferred, _ := m["isPreferred"].(bool)
		switch {
		case sel.Title != "" && title != sel.Title,
			sel.Kind != "" && kind != sel.Kind && !strings.HasPrefix(kind, sel.Kind+"."),
			sel.Preferred != nil && preferred != *sel.Preferred,
			sel.Code != "" && !fixesCode(m, sel.Code):
			continue
		}
		return m
	}
	return nil
}

// fixesCode reports whether the action names a diagnostic with code,
// which may be a number or a string.
func fixesCode(action map[string]any, code string) bool {
	diags, _ := action["diagnostics"].([]any)
	for _, d := range diags {
		if m, ok := d.(map[string]any); ok && m["code"] != nil && fmt.Sprint(m["code"]) == code {
			return true
		}
	}
	return false
}

func describeSelect(s *schema.ActionSelect) string {
	var parts []string
	if s.Title != "" {
		parts = append(parts, fmt.Sprintf("title %q", s.Title))
	}
	if s.Kind != "" {
		parts = append(parts, "kind "+s.Kind)
	}
	if s.Code != "" {
		parts = append(parts, "diagnostic code "+s.Code)
	}
	if s.Preferred != nil {
		parts = append(parts, fmt.Sprintf("preferred %t", *s.Preferred))
	}
	return strings.Join(parts, ", ")
}

func titles(actions []any) string {
	var out []string
	for _, a := range actions {
		if m, ok := a.(map[string]any); ok {
			out = append(out, fmt.Sprintf("%q", m["title"]))
		}
	}
	if len(out) == 0 {
		return "none"
	}
	return strings.Join(out, ", ")
}
