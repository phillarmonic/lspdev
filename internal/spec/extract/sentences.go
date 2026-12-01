package extract

import (
	"regexp"
	"strings"

	"github.com/phillarmonic/lspdev/internal/spec"
)

// sentenceEndRE finds a sentence boundary: terminal punctuation, whitespace,
// then something that starts a sentence.
var sentenceEndRE = regexp.MustCompile("[.!?][)\"']?\\s+[A-Z`\"(\\[]")

// sentences splits prose at sentence boundaries. Abbreviations followed by a
// lowercase word ("e.g. the") do not split.
func sentences(text string) []string {
	var out []string
	for {
		loc := sentenceEndRE.FindStringIndex(text)
		if loc == nil {
			break
		}
		cut := loc[1] - 1
		if s := strings.TrimSpace(text[:cut]); s != "" {
			out = append(out, s)
		}
		text = text[cut:]
	}
	if s := strings.TrimSpace(text); s != "" {
		out = append(out, s)
	}
	return out
}

// The spec writes most requirements in lowercase, so must, should, and may
// match in any case. SHALL, REQUIRED, RECOMMENDED, and OPTIONAL only count in
// uppercase: in lowercase they are ordinary words ("an optional property").
var keywordRules = []struct {
	re *regexp.Regexp
	kw spec.Keyword
}{
	{regexp.MustCompile(`(?i:\bmust\s+not\b)|\bSHALL\s+NOT\b`), spec.MustNot},
	{regexp.MustCompile(`(?i:\bmust\b)|\bSHALL\b|\bREQUIRED\b`), spec.Must},
	{regexp.MustCompile(`(?i:\bshould\s+not\b)|\bNOT\s+RECOMMENDED\b`), spec.ShouldNot},
	{regexp.MustCompile(`(?i:\bshould\b)|\bRECOMMENDED\b`), spec.Should},
	{regexp.MustCompile(`(?i:\bmay\b)|\bOPTIONAL\b`), spec.May},
}

// classify returns the strongest keyword in s.
func classify(s string) (spec.Keyword, bool) {
	for _, r := range keywordRules {
		if r.re.MatchString(s) {
			return r.kw, true
		}
	}
	return "", false
}
