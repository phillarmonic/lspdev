package fuzz

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/scenario/suitefile"
	"github.com/phillarmonic/lspdev/internal/trace"
)

// SuiteOptions say what the reproducer runs against.
type SuiteOptions struct {
	Spec   string
	Client string
	// LanguageID and FailOn are the ones the run used.
	LanguageID string
	FailOn     engine.Severity
	// Target is the suite's target mapping, such as {command: [...]}.
	Target suitefile.Map
}

// rootToken stands for the workspace root while the steps are built, so
// escaping a literal "${" in document text never touches the variable.
const rootToken = "\x00root"

// Reproducer writes the finding's session as a scenario suite. Every
// message is sent raw, exactly as the fuzz run sent it, so positions
// are counted in the encoding the server negotiated then. A request the
// server answered with an error expects that error. A cancelled request
// becomes its $/cancelRequest alone, because a suite cannot cancel a
// request it is waiting for.
func Reproducer(f *Finding, opts SuiteOptions) ([]byte, error) {
	enc, err := document.ParseEncoding(f.Encoding)
	if err != nil {
		return nil, err
	}
	p := newPlanner(rootToken, opts.LanguageID, enc, func(m string) bool { return slices.Contains(f.Supported, m) })
	var steps []any
	for i, op := range f.Ops {
		for _, m := range p.plan(i, op) {
			steps = append(steps, f.steps(m)...)
		}
	}
	if len(steps) == 0 {
		return nil, errors.New("the finding's session sends nothing")
	}
	what := f.Kind
	if f.Rule != "" {
		what += " " + f.Rule
	}
	doc := suitefile.Map{
		{K: "schema_version", V: 1},
		{K: "name", V: "fuzz seed " + strconv.FormatUint(f.Seed, 10)},
		{K: "description", V: fmt.Sprintf("Found by lspdev fuzz --seed %d --runs 1: %s: %s. Shrunk from %d operations to %d.", f.Seed, f.Kind, f.Detail, f.Found, len(f.Ops))},
		{K: "target", V: opts.Target},
		{K: "spec", V: opts.Spec},
		{K: "client_profiles", V: suitefile.Flow{opts.Client}},
	}
	if opts.FailOn != "" && opts.FailOn != engine.SeverityError {
		doc = append(doc, suitefile.KV{K: "conformance", V: suitefile.Map{{K: "fail_on", V: string(opts.FailOn)}}})
	}
	doc = append(doc, suitefile.KV{K: "cases", V: []any{suitefile.Map{
		{K: "name", V: "reproduce the " + what},
		{K: "steps", V: steps},
	}}})
	return suitefile.Encode(doc)
}

func (f *Finding) steps(m message) []any {
	cancelStep := func(n int) any {
		return suitefile.Map{{K: "notify", V: suitefile.Map{
			{K: "method", V: "$/cancelRequest"},
			{K: "params", V: map[string]any{"id": "lspdev-fuzz-" + strconv.Itoa(m.op) + "-" + strconv.Itoa(n)}},
		}}}
	}
	params := suiteValue(m.params)
	op := suitefile.Map{{K: "method", V: m.method}, {K: "params", V: params}}
	if m.notify {
		return []any{suitefile.Map{{K: "notify", V: op}}}
	}
	request := suitefile.Map{{K: "request", V: op}}
	if code, ok := f.Codes[m.op]; ok {
		request = append(request, suitefile.KV{K: "expect_error", V: suitefile.Map{{K: "code", V: code}}})
	}
	switch {
	case m.storm:
		var out []any
		for k := range m.count {
			if k%2 == 1 {
				out = append(out, cancelStep(k))
			} else {
				out = append(out, request)
			}
		}
		return out
	case m.cancel:
		return []any{cancelStep(0)}
	}
	return []any{request}
}

// suiteValue escapes a literal "${" and turns the root placeholder into
// ${root_uri}.
func suiteValue(v map[string]any) any {
	return trace.MapStrings(clone(v), func(s string) string {
		s = strings.ReplaceAll(s, "${", "$${")
		return strings.ReplaceAll(s, rootToken, "${root_uri}")
	})
}

// clone copies the maps and slices of a value, so escaping never edits
// what the planner built.
func clone(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = clone(e)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = clone(e)
		}
		return out
	}
	return v
}
