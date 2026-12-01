package diff

import (
	"fmt"
	"strings"
)

// Policy decides which changes fail a comparison.
type Policy struct {
	// FailOn is the least severity that fails. Default Additive.
	FailOn Severity
	// Ignore lists JSON pointers whose changes, and their children's, are
	// reported as ignored and never fail.
	Ignore []string
}

// Outcome is a comparison after the policy.
type Outcome struct {
	Result
	// Failing are the changes at or above FailOn.
	Failing []Item `json:"failing"`
	// Ignored are the changes an Ignore path matched.
	Ignored []Item `json:"ignored"`
}

// Apply splits a result's changes into failing, passing, and ignored.
func (p Policy) Apply(r Result) Outcome {
	failOn := p.FailOn
	if failOn == "" {
		failOn = Additive
	}
	out := Outcome{Verdict: r.Verdict, Items: []Item{}, Failing: []Item{}, Ignored: []Item{}}
	for _, it := range r.Items {
		if p.ignored(it.Path) {
			out.Ignored = append(out.Ignored, it)
			continue
		}
		out.Items = append(out.Items, it)
		if it.Severity.Rank() >= failOn.Rank() {
			out.Failing = append(out.Failing, it)
		}
	}
	if out.Verdict == Changed && len(out.Items) == 0 {
		out.Verdict = Equal
	}
	return out
}

func (p Policy) ignored(path string) bool {
	for _, rule := range p.Ignore {
		rule = strings.TrimSuffix(strings.TrimSpace(rule), "/")
		if rule != "" && (path == rule || strings.HasPrefix(path, rule+"/")) {
			return true
		}
	}
	return false
}

// ParseSeverity reads a --fail-on value.
func ParseSeverity(s string) (Severity, error) {
	switch v := Severity(strings.ToLower(strings.TrimSpace(s))); v {
	case "":
		return Additive, nil
	case Metadata, Additive, Breaking:
		return v, nil
	}
	return "", fmt.Errorf("unknown severity %q: use metadata, additive, or breaking", s)
}
