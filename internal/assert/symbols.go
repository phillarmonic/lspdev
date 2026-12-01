package assert

import (
	"fmt"
	"strings"

	"github.com/phillarmonic/lspdev/internal/lspenum"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

func evalSymbols(want []schema.SymbolExpect, ctx *Context) Result {
	list, ok := ctx.Result.([]any)
	if ctx.Result == nil {
		list, ok = []any{}, true
	}
	if !ok {
		return fail("symbols", "", "%s is not a list of symbols", kindOf(ctx.Result))
	}
	var missing []string
	if err := matchSymbols(want, list, "", ctx, &missing); err != nil {
		return fail("symbols", "", "%v", err)
	}
	if len(missing) == 0 {
		return pass("symbols", "")
	}
	var tree strings.Builder
	writeTree(&tree, list, "")
	r := fail("symbols", "", "%d expected symbol(s) not found", len(missing))
	r.Diff = bullets("expected, not found", missing) + "the server returned:\n" + tree.String()
	return r
}

// matchSymbols matches each expected symbol to a distinct symbol at this
// level, then its children against that symbol's children.
func matchSymbols(want []schema.SymbolExpect, have []any, parent string, ctx *Context, missing *[]string) error {
	var resolveErr error
	got := assign(len(want), len(have), func(w, h int) bool {
		ok, err := symbolMatches(want[w], have[h], ctx)
		if err != nil && resolveErr == nil {
			resolveErr = err
		}
		return ok
	})
	if resolveErr != nil {
		return resolveErr
	}
	for w, h := range got {
		name := parent + want[w].Name
		if h < 0 {
			*missing = append(*missing, describeSymbol(want[w], name))
			continue
		}
		if len(want[w].Children) > 0 {
			m, _ := have[h].(map[string]any)
			children, _ := m["children"].([]any)
			if err := matchSymbols(want[w].Children, children, name+" > ", ctx, missing); err != nil {
				return err
			}
		}
	}
	return nil
}

func symbolMatches(want schema.SymbolExpect, v any, ctx *Context) (bool, error) {
	m, _ := v.(map[string]any)
	if m["name"] != want.Name ||
		want.Kind != "" && !enumIs("SymbolKind", want.Kind, m["kind"]) ||
		want.Detail != "" && m["detail"] != want.Detail {
		return false, nil
	}
	if want.Range != nil {
		r, err := ctx.Docs.Range(ctx.Doc, *want.Range)
		if err != nil {
			return false, err
		}
		got, ok := asRange(m["range"])
		if loc, isInfo := m["location"].(map[string]any); isInfo {
			got, ok = asRange(loc["range"])
		}
		if !ok || got != r {
			return false, nil
		}
	}
	return true, nil
}

func describeSymbol(s schema.SymbolExpect, name string) string {
	var parts []string
	if s.Kind != "" {
		parts = append(parts, s.Kind)
	}
	if s.Detail != "" {
		parts = append(parts, fmt.Sprintf("detail %q", s.Detail))
	}
	if s.Range != nil {
		parts = append(parts, "with a range")
	}
	if len(parts) == 0 {
		return name
	}
	return name + " (" + strings.Join(parts, ", ") + ")"
}

// writeTree prints symbols one per line, children indented:
//
//	x variable 0:4-0:5
//	  y field 1:2-1:3
func writeTree(b *strings.Builder, list []any, indent string) {
	for _, v := range list {
		m, _ := v.(map[string]any)
		fmt.Fprintf(b, "  %s%v %s", indent, m["name"], lspenum.Name("SymbolKind", m["kind"]))
		rng := m["range"]
		if loc, ok := m["location"].(map[string]any); ok {
			rng = loc["range"]
		}
		if r, ok := asRange(rng); ok {
			b.WriteString(" " + r.String())
		}
		b.WriteString("\n")
		if children, ok := m["children"].([]any); ok {
			writeTree(b, children, indent+"  ")
		}
	}
}
