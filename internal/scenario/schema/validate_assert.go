package schema

import (
	"regexp"
	"strings"

	"github.com/phillarmonic/lspdev/internal/jsonpath"
	"github.com/phillarmonic/lspdev/internal/lspenum"
)

func (v *validator) assertion(p string, a *Assertion, doc string, cs *caseScope) {
	ms := a.matchers()
	if len(ms) != 1 {
		v.add(p, "needs exactly one of %s", strings.Join(MatcherNames, ", "))
		return
	}
	m := ms[0]
	if a.Path != "" {
		if ReadsPath(m) {
			v.jsonPath(p+"/path", a.Path, false)
		} else {
			v.add(p+"/path", "applies to equals, subset, contains, matches, exists, count, golden, schema, and range, not %s", m)
		}
	}
	if len(a.Ignore) > 0 {
		if m != "equals" && m != "golden" {
			v.add(p+"/ignore", "applies to equals and golden, not %s", m)
		}
		for i, ig := range a.Ignore {
			v.jsonPath(index(p+"/ignore", i), ig, true)
		}
	}
	switch m {
	case "equals", "subset", "contains":
		raw := map[string][]byte{"equals": a.Equals, "subset": a.Subset, "contains": a.Contains}[m]
		v.interp(p+"/"+m, string(raw), cs)
		if m == "subset" && a.Subset.Kind() != '{' && a.Subset.Kind() != '[' {
			v.add(p+"/subset", "must be an object or an array; use equals for a scalar")
		}
	case "matches":
		v.regexp(p+"/matches", a.Matches)
		v.interp(p+"/matches", a.Matches, cs)
	case "count":
		if *a.Count < 0 {
			v.add(p+"/count", "must not be negative")
		}
	case "schema":
		if k := a.Schema.Kind(); k != '{' && k != '"' {
			v.add(p+"/schema", "must be a JSON Schema object or the path of a schema file")
		}
	case "range":
		if doc == "" {
			v.add(p+"/range", "needs a step whose operation names a doc")
		} else {
			v.rangeRef(p+"/range", doc, *a.Range, cs)
		}
	case "latency":
		v.duration(p+"/latency", a.Latency)
	case "no_violations":
		if !*a.NoViolations {
			v.add(p+"/no_violations", "must be true")
		}
	case "text":
		v.text(p+"/text", a.Text, cs)
	case "diagnostics":
		v.diagnosticsAssert(p+"/diagnostics", a.Diagnostics, doc, cs)
	case "locations":
		for i, l := range a.Locations {
			lp := index(p+"/locations", i)
			v.doc(lp+"/doc", l.Doc)
			v.rangeRef(lp+"/range", l.Doc, l.Range, cs)
		}
	case "labels":
		v.labels(p+"/labels", a.Labels)
	case "symbols":
		v.symbols(p+"/symbols", a.Symbols, doc, cs)
	case "files":
		v.files(p+"/files", a.Files)
	case "after":
		if !cleanRelative(strings.TrimSuffix(a.After, "/")) {
			v.add(p+"/after", "must be a relative directory, with / separators")
		}
	}
}

func (v *validator) text(p string, t *TextAssert, cs *caseScope) {
	n := 0
	if t.Equals != nil {
		n++
		v.interp(p+"/equals", *t.Equals, cs)
	}
	if t.Contains != "" {
		n++
		v.interp(p+"/contains", t.Contains, cs)
	}
	if t.Matches != "" {
		n++
		v.regexp(p+"/matches", t.Matches)
	}
	if t.Golden != "" {
		n++
	}
	if n != 1 {
		v.add(p, "needs exactly one of equals, contains, matches, or golden")
	}
}

func (v *validator) diagnosticsAssert(p string, d *DiagnosticsAssert, doc string, cs *caseScope) {
	if len(d.Items) == 0 && !d.Exact {
		v.add(p, "set items, exact, or both; exact with no items asserts there are none")
	}
	for i, it := range d.Items {
		ip := index(p+"/items", i)
		if it.Range != nil && it.At != nil {
			v.add(ip, "set range or at, not both")
		}
		v.enumName(ip+"/severity", "DiagnosticSeverity", it.Severity)
		for j, tag := range it.Tags {
			v.enumName(index(ip+"/tags", j), "DiagnosticTag", tag)
		}
		if it.MessageMatches != "" {
			v.regexp(ip+"/message_matches", it.MessageMatches)
		}
		for j, r := range it.Related {
			rp := index(ip+"/related", j)
			v.doc(rp+"/doc", r.Doc)
			if r.Range != nil {
				v.rangeRef(rp+"/range", r.Doc, *r.Range, cs)
			}
		}
		if (it.Range != nil || it.At != nil) && doc == "" {
			v.add(ip, "a range or position needs a step whose operation names a doc")
			continue
		}
		if it.Range != nil {
			v.rangeRef(ip+"/range", doc, *it.Range, cs)
		}
		if it.At != nil {
			v.position(ip+"/at", doc, *it.At, cs)
		}
	}
}

func (v *validator) labels(p string, l *LabelsAssert) {
	if len(l.Include)+len(l.Exclude)+len(l.Order)+len(l.Kinds) == 0 {
		v.add(p, "set include, exclude, order, or kinds")
	}
	if len(l.Order) == 1 {
		v.add(p+"/order", "name at least two labels")
	}
	for _, label := range sortedKeys(l.Kinds) {
		kind := l.Kinds[label]
		_, completion := lspenum.Value("CompletionItemKind", kind)
		_, symbol := lspenum.Value("SymbolKind", kind)
		if !completion && !symbol {
			v.add(joinPointer(p+"/kinds", label), "%q is not a CompletionItemKind or SymbolKind, such as function or variable", kind)
		}
	}
}

func (v *validator) symbols(p string, list []SymbolExpect, doc string, cs *caseScope) {
	for i, s := range list {
		sp := index(p, i)
		if strings.TrimSpace(s.Name) == "" {
			v.add(sp+"/name", "required")
		}
		v.enumName(sp+"/kind", "SymbolKind", s.Kind)
		if s.Range != nil {
			if doc == "" {
				v.add(sp+"/range", "needs a step whose operation names a doc")
			} else {
				v.rangeRef(sp+"/range", doc, *s.Range, cs)
			}
		}
		v.symbols(sp+"/children", s.Children, doc, cs)
	}
}

func (v *validator) files(p string, files map[string]string) {
	if len(files) == 0 {
		v.add(p, "name at least one document")
	}
	for _, k := range sortedKeys(files) {
		fp := joinPointer(p, k)
		if !cleanRelative(k) {
			v.add(fp, "must be a relative path inside the workspace, with / separators")
		}
		if strings.TrimSpace(files[k]) == "" {
			v.add(fp, "must name a golden file")
		}
	}
}

// enumName checks a name is an entry of an LSP enumeration.
func (v *validator) enumName(p, enum, name string) {
	if name == "" {
		return
	}
	if _, ok := lspenum.Value(enum, name); !ok {
		v.add(p, "%q is not a %s: %s", name, enum, strings.Join(lspenum.Names(enum), ", "))
	}
}

func (v *validator) regexp(p, expr string) {
	if _, err := regexp.Compile(expr); err != nil {
		v.add(p, "invalid regular expression: %v", err)
	}
}

func (v *validator) jsonPath(p, expr string, required bool) {
	if expr == "" {
		if required {
			v.add(p, "required")
		}
		return
	}
	if _, err := jsonpath.Parse(expr); err != nil {
		v.add(p, "must be a JSON path such as $.contents.value: %v", err)
	}
}
