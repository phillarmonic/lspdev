package assert

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/lspenum"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// labelled is one entry of a list result, by the name a user sees.
type labelled struct {
	kind  any
	label string
	enum  string
	sort  string
}

// labelList reads completion items (a list or a CompletionList), document
// symbols with their children, symbol information, code actions,
// commands, and code lenses. Completion items come back in the order a
// client shows them: by sortText, falling back to the label.
func labelList(v any) ([]labelled, error) {
	if m, ok := v.(map[string]any); ok {
		if items, ok := m["items"]; ok {
			v = items
		}
	}
	list, ok := v.([]any)
	if v == nil {
		list, ok = []any{}, true
	}
	if !ok {
		return nil, fmt.Errorf("%s is not a list", kindOf(v))
	}
	var out []labelled
	var walk func([]any)
	walk = func(list []any) {
		for _, x := range list {
			m, _ := x.(map[string]any)
			l := labelled{kind: m["kind"]}
			switch {
			case m["label"] != nil:
				l.label, l.enum = fmt.Sprint(m["label"]), "CompletionItemKind"
				l.sort, _ = m["sortText"].(string)
				if l.sort == "" {
					l.sort = l.label
				}
			case m["name"] != nil:
				l.label, l.enum = fmt.Sprint(m["name"]), "SymbolKind"
			case m["title"] != nil:
				l.label = fmt.Sprint(m["title"])
			default:
				if c, ok := m["command"].(map[string]any); ok {
					l.label = fmt.Sprint(c["title"])
				}
			}
			out = append(out, l)
			if children, ok := m["children"].([]any); ok {
				walk(children)
			}
		}
	}
	walk(list)
	if len(out) > 0 && out[0].enum == "CompletionItemKind" {
		slices.SortStableFunc(out, func(a, b labelled) int { return cmp.Compare(a.sort, b.sort) })
	}
	return out, nil
}

func evalLabels(l *schema.LabelsAssert, ctx *Context) Result {
	items, err := labelList(ctx.Result)
	if err != nil {
		return fail("labels", "", "%v", err)
	}
	first := map[string]int{}
	labels := make([]string, len(items))
	for i, it := range items {
		labels[i] = it.label
		if _, seen := first[it.label]; !seen {
			first[it.label] = i
		}
	}
	var problems []string
	for _, want := range l.Include {
		if _, ok := first[want]; !ok {
			problems = append(problems, fmt.Sprintf("%q is missing", want))
		}
	}
	for _, not := range l.Exclude {
		if _, ok := first[not]; ok {
			problems = append(problems, fmt.Sprintf("%q is present", not))
		}
	}
	prev := ""
	for _, label := range l.Order {
		i, ok := first[label]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("%q is missing, so the order cannot hold", label))
		case prev != "" && i < first[prev]:
			problems = append(problems, fmt.Sprintf("%q comes before %q", label, prev))
		}
		if ok {
			prev = label
		}
	}
	for _, label := range slices.Sorted(maps.Keys(l.Kinds)) {
		i, ok := first[label]
		if !ok {
			problems = append(problems, fmt.Sprintf("%q is missing, so its kind cannot be checked", label))
			continue
		}
		it := items[i]
		if it.enum == "" || !enumIs(it.enum, l.Kinds[label], it.kind) {
			got := "no kind"
			if it.kind != nil {
				got = lspenum.Name(it.enum, it.kind)
			}
			problems = append(problems, fmt.Sprintf("%q is %s, not %s", label, got, l.Kinds[label]))
		}
	}
	if len(problems) == 0 {
		return pass("labels", "")
	}
	r := fail("labels", "", "%s", strings.Join(problems, "; "))
	r.Actual = labels
	r.Diff = bullets(fmt.Sprintf("the result has %d", len(labels)), labels)
	return r
}
