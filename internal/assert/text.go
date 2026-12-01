package assert

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/phillarmonic/lspdev/internal/scenario/schema"
	"github.com/phillarmonic/lspdev/internal/unidiff"
)

// Text extracts the readable text of a result: a hover's contents, the
// active signature's label and documentation, MarkupContent, a
// MarkedString, or a plain string. Parts of a MarkedString array are
// separated by a blank line, and a language-tagged MarkedString becomes a
// fenced code block, the way clients render it. The text is normalized:
// LF line endings, no trailing spaces, no leading or trailing blank lines,
// and at most one blank line in a row.
func Text(v any) (string, error) {
	s, err := rawText(v)
	return normalize(s), err
}

func rawText(v any) (string, error) {
	switch t := v.(type) {
	case nil:
		return "", errors.New("the result is null")
	case string:
		return t, nil
	case []any:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			s, err := rawText(x)
			if err != nil {
				return "", err
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, "\n\n"), nil
	case map[string]any:
		if c, ok := t["contents"]; ok {
			return rawText(c)
		}
		if sigs, ok := t["signatures"].([]any); ok {
			return signatureText(t, sigs)
		}
		if value, ok := t["value"].(string); ok {
			if lang, ok := t["language"].(string); ok {
				return "```" + lang + "\n" + value + "\n```", nil
			}
			return value, nil
		}
	}
	return "", fmt.Errorf("%s has no text: expected a hover, signature help, MarkupContent, or string", kindOf(v))
}

func signatureText(help map[string]any, sigs []any) (string, error) {
	if len(sigs) == 0 {
		return "", errors.New("the signature help has no signatures")
	}
	i := 0
	if n, ok := help["activeSignature"].(float64); ok && int(n) < len(sigs) {
		i = int(n)
	}
	sig, _ := sigs[i].(map[string]any)
	label, _ := sig["label"].(string)
	if doc, ok := sig["documentation"]; ok {
		d, err := rawText(doc)
		if err != nil {
			return "", err
		}
		return label + "\n\n" + d, nil
	}
	return label, nil
}

var blankRuns = regexp.MustCompile(`\n{3,}`)

func normalize(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	s = strings.Trim(strings.Join(lines, "\n"), "\n")
	return blankRuns.ReplaceAllString(s, "\n\n")
}

func evalText(t *schema.TextAssert, ctx *Context) Result {
	text, err := Text(ctx.Result)
	if err != nil {
		return fail("text", "", "%v", err)
	}
	r := Result{Matcher: "text", Actual: text}
	switch {
	case t.Equals != nil:
		want := normalize(*t.Equals)
		r.Expected = want
		if text != want {
			r.Message = "the text differs"
			r.Diff = unidiff.Diff("expected", "actual", want+"\n", text+"\n")
			return r
		}
	case t.Contains != "":
		r.Expected = t.Contains
		if !strings.Contains(text, t.Contains) {
			r.Message = fmt.Sprintf("the text does not contain %q", t.Contains)
			r.Diff = text + "\n"
			return r
		}
	case t.Matches != "":
		r.Expected = t.Matches
		re, err := regexp.Compile(t.Matches)
		if err != nil {
			r.Message = err.Error()
			return r
		}
		if !re.MatchString(text) {
			r.Message = fmt.Sprintf("the text does not match /%s/", t.Matches)
			r.Diff = text + "\n"
			return r
		}
	case t.Golden != "":
		g := golden{matcher: "text", file: t.Golden, dir: ctx.Dir, update: ctx.Update}
		want := []byte(text + "\n")
		have, err := g.read()
		switch {
		case err != nil:
			return fail("text", "", "read %s: %v", t.Golden, err)
		case have == nil:
			return g.missing(want)
		case normalize(string(have)) != text:
			return g.differs([]byte(normalize(string(have))+"\n"), want, "the text")
		}
	}
	r.Passed = true
	return r
}
