package assert

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/lspenum"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// diagnosticList reads diagnostics from what a diagnostics step returns:
// a list, publishDiagnostics params, or a full pull report.
func diagnosticList(v any) ([]map[string]any, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case []any:
		out := make([]map[string]any, 0, len(t))
		for _, x := range t {
			m, ok := x.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("a diagnostic is %s, not an object", kindOf(x))
			}
			out = append(out, m)
		}
		return out, nil
	case map[string]any:
		if t["kind"] == "unchanged" {
			return nil, errors.New("the pull report is unchanged, so it has no diagnostics to check")
		}
		for _, key := range []string{"items", "diagnostics"} {
			if list, ok := t[key]; ok {
				return diagnosticList(list)
			}
		}
	}
	return nil, fmt.Errorf("%s is not a list of diagnostics", kindOf(v))
}

// diagExpect is an expected diagnostic with its references resolved.
type diagExpect struct {
	re      *regexp.Regexp
	rng     *document.Range
	pos     *document.Position
	related []relatedExpect
	schema.DiagnosticExpect
}

type relatedExpect struct {
	rng *document.Range
	uri string
	schema.RelatedExpect
}

func evalDiagnostics(d *schema.DiagnosticsAssert, ctx *Context) Result {
	actual, err := diagnosticList(ctx.Result)
	if err != nil {
		return fail("diagnostics", "", "%v", err)
	}
	wants := make([]diagExpect, len(d.Items))
	for i, it := range d.Items {
		if wants[i], err = resolveDiag(it, ctx); err != nil {
			return fail("diagnostics", "", "item %d: %v", i, err)
		}
	}
	got := assign(len(wants), len(actual), func(w, h int) bool { return wants[w].matches(actual[h], ctx) })
	var missing, unexpected []string
	used := make([]bool, len(actual))
	for w, h := range got {
		if h < 0 {
			missing = append(missing, wants[w].describe())
		} else {
			used[h] = true
		}
	}
	if d.Exact {
		for h, u := range used {
			if !u {
				unexpected = append(unexpected, describeDiag(actual[h]))
			}
		}
	}
	if len(missing)+len(unexpected) == 0 {
		return pass("diagnostics", "")
	}
	all := make([]string, len(actual))
	for i, x := range actual {
		all[i] = describeDiag(x)
	}
	var msg []string
	if len(missing) > 0 {
		msg = append(msg, fmt.Sprintf("%d expected not found", len(missing)))
	}
	if len(unexpected) > 0 {
		msg = append(msg, fmt.Sprintf("%d unexpected", len(unexpected)))
	}
	r := fail("diagnostics", "", "%s", strings.Join(msg, ", "))
	r.Diff = bullets("expected, not found", missing) + bullets("unexpected", unexpected) + bullets(fmt.Sprintf("the server reported %d", len(actual)), all)
	return r
}

func resolveDiag(it schema.DiagnosticExpect, ctx *Context) (diagExpect, error) {
	e := diagExpect{DiagnosticExpect: it}
	if it.Range != nil {
		r, err := ctx.Docs.Range(ctx.Doc, *it.Range)
		if err != nil {
			return e, err
		}
		e.rng = &r
	}
	if it.At != nil {
		p, err := ctx.Docs.Position(ctx.Doc, *it.At)
		if err != nil {
			return e, err
		}
		e.pos = &p
	}
	if it.MessageMatches != "" {
		re, err := regexp.Compile(it.MessageMatches)
		if err != nil {
			return e, err
		}
		e.re = re
	}
	for _, rel := range it.Related {
		re := relatedExpect{RelatedExpect: rel, uri: ctx.Docs.URI(rel.Doc)}
		if rel.Range != nil {
			r, err := ctx.Docs.Range(rel.Doc, *rel.Range)
			if err != nil {
				return e, err
			}
			re.rng = &r
		}
		e.related = append(e.related, re)
	}
	return e, nil
}

func (e diagExpect) matches(d map[string]any, ctx *Context) bool {
	rng, ok := asRange(d["range"])
	if !ok {
		return false
	}
	message, _ := d["message"].(string)
	switch {
	case e.rng != nil && rng != *e.rng,
		e.pos != nil && !covers(rng, *e.pos),
		e.Severity != "" && !enumIs("DiagnosticSeverity", e.Severity, d["severity"]),
		e.Code != "" && (d["code"] == nil || fmt.Sprint(d["code"]) != e.Code),
		e.Source != "" && d["source"] != e.Source,
		e.Message != "" && !strings.Contains(message, e.Message),
		e.re != nil && !e.re.MatchString(message):
		return false
	}
	tags, _ := d["tags"].([]any)
	for _, tag := range e.Tags {
		want, _ := lspenum.Value("DiagnosticTag", tag)
		if !containsValue(tags, want) {
			return false
		}
	}
	related, _ := d["relatedInformation"].([]any)
	got := assign(len(e.related), len(related), func(w, h int) bool { return e.related[w].matches(related[h]) })
	for _, h := range got {
		if h < 0 {
			return false
		}
	}
	return true
}

func (e relatedExpect) matches(v any) bool {
	m, _ := v.(map[string]any)
	loc, _ := m["location"].(map[string]any)
	uri, _ := loc["uri"].(string)
	rng, ok := asRange(loc["range"])
	message, _ := m["message"].(string)
	return ok && sameURI(uri, e.uri) && (e.rng == nil || rng == *e.rng) && strings.Contains(message, e.Message)
}

// covers reports whether a range holds a position; an empty range holds
// the position it sits at.
func covers(r document.Range, p document.Position) bool {
	return !p.Less(r.Start) && !r.End.Less(p)
}

// enumIs reports whether a wire value is the named enumeration entry.
func enumIs(enum, name string, v any) bool {
	want, ok := lspenum.Value(enum, name)
	return ok && v != nil && fmt.Sprint(v) == fmt.Sprint(want)
}

func containsValue(list []any, v any) bool {
	for _, x := range list {
		if fmt.Sprint(x) == fmt.Sprint(v) {
			return true
		}
	}
	return false
}

func (e diagExpect) describe() string {
	var parts []string
	switch {
	case e.rng != nil:
		parts = append(parts, e.rng.String())
	case e.pos != nil:
		parts = append(parts, "at "+e.pos.String())
	}
	for _, f := range [][2]string{{"severity", e.Severity}, {"code", e.Code}, {"source", e.Source}} {
		if f[1] != "" {
			parts = append(parts, f[0]+" "+f[1])
		}
	}
	if e.Message != "" {
		parts = append(parts, fmt.Sprintf("message containing %q", e.Message))
	}
	if e.MessageMatches != "" {
		parts = append(parts, fmt.Sprintf("message matching /%s/", e.MessageMatches))
	}
	if len(e.Tags) > 0 {
		parts = append(parts, "tags "+strings.Join(e.Tags, ", "))
	}
	if len(e.related) > 0 {
		parts = append(parts, fmt.Sprintf("%d related", len(e.related)))
	}
	return strings.Join(parts, ", ")
}

// describeDiag prints a diagnostic on one line:
//
//	1:16-1:17 error undefined: z is not defined (lab)
func describeDiag(d map[string]any) string {
	var b strings.Builder
	if r, ok := asRange(d["range"]); ok {
		b.WriteString(r.String())
	}
	if s := d["severity"]; s != nil {
		b.WriteString(" " + lspenum.Name("DiagnosticSeverity", s))
	}
	if c := d["code"]; c != nil {
		b.WriteString(" " + fmt.Sprint(c))
	}
	fmt.Fprintf(&b, ": %v", d["message"])
	if s, ok := d["source"].(string); ok {
		b.WriteString(" (" + s + ")")
	}
	if tags, ok := d["tags"].([]any); ok && len(tags) > 0 {
		names := make([]string, len(tags))
		for i, t := range tags {
			names[i] = lspenum.Name("DiagnosticTag", t)
		}
		b.WriteString(" [" + strings.Join(names, ", ") + "]")
	}
	return b.String()
}
