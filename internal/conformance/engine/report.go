package engine

import (
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Violation is one broken rule.
type Violation struct {
	Rule     string   `json:"rule"`
	Title    string   `json:"title"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	// Spec is the LSP version the session was judged against.
	Spec     string `json:"spec"`
	Section  string `json:"section"`
	Citation string `json:"citation"`
	// Method is the message's method; for a response, the request's.
	Method string `json:"method,omitzero"`
	// Path is a JSON pointer into the message.
	Path         string   `json:"path,omitzero"`
	URI          string   `json:"uri,omitzero"`
	Requirements []string `json:"requirements,omitzero"`
	// Seq is the message's sequence number on the connection, from 1, or
	// 0 for a violation of the session as a whole.
	Seq uint64 `json:"seq,omitzero"`
	// From is the side that sent the message.
	From Side `json:"from,omitzero"`
}

// Suppression silences one rule, or every rule with "*", for the
// documents whose URI matches a path.Match glob. An empty URI matches
// every violation, including those that name no document.
type Suppression struct {
	Rule string `json:"rule"`
	URI  string `json:"uri,omitzero"`
}

func (s Suppression) matches(v Violation) bool {
	if s.Rule != "*" && s.Rule != v.Rule {
		return false
	}
	if s.URI == "" {
		return true
	}
	ok, _ := path.Match(s.URI, v.URI)
	return v.URI != "" && ok
}

// Counts are violations by severity.
type Counts struct {
	Error   int `json:"error"`
	Warning int `json:"warning"`
	Info    int `json:"info"`
}

func (c *Counts) add(s Severity) {
	switch s {
	case SeverityError:
		c.Error++
	case SeverityWarning:
		c.Warning++
	default:
		c.Info++
	}
}

// Report is everything the engine found in one session.
type Report struct {
	// Spec is the LSP version the session was judged against.
	Spec       string      `json:"spec"`
	Rules      []string    `json:"rules"`
	Violations []Violation `json:"violations"`
	// RuleErrors are rules that panicked: bugs in lspdev, not the server.
	RuleErrors []string `json:"ruleErrors,omitzero"`
	Counts     Counts   `json:"counts"`
	// Suppressed counts violations an allow-list or suppression silenced.
	Suppressed int `json:"suppressed"`
}

// Err is the exit class the report earns: internal when a rule panicked,
// protocol when there is an error-level violation, nil otherwise.
// Warnings and info never fail a run.
func (r *Report) Err() error {
	if len(r.RuleErrors) > 0 {
		return errclass.Internal{Err: errors.New("conformance rule failed: " + strings.Join(r.RuleErrors, "; "))}
	}
	if r.Counts.Error > 0 {
		return errclass.Protocol{Err: fmt.Errorf("%d conformance error(s)", r.Counts.Error)}
	}
	return nil
}

// Human writes one line per violation and a summary.
//
//	error LSP-LIFE-001 #4 server initialize /result: message
//	  spec 3.17 https://...#initialize
func (r *Report) Human(w io.Writer) error {
	var b strings.Builder
	for _, v := range r.Violations {
		fmt.Fprintf(&b, "%-7s %s", v.Severity, v.Rule)
		if v.Seq > 0 {
			fmt.Fprintf(&b, " #%d %s", v.Seq, v.From)
		}
		for _, s := range []string{v.Method, v.URI, v.Path} {
			if s != "" {
				b.WriteString(" " + s)
			}
		}
		fmt.Fprintf(&b, ": %s\n  %s\n", v.Message, v.Citation)
	}
	fmt.Fprintf(&b, "%d rules, LSP %s: %d errors, %d warnings, %d info", len(r.Rules), r.Spec, r.Counts.Error, r.Counts.Warning, r.Counts.Info)
	if r.Suppressed > 0 {
		fmt.Fprintf(&b, ", %d suppressed", r.Suppressed)
	}
	b.WriteString("\n")
	for _, e := range r.RuleErrors {
		fmt.Fprintf(&b, "internal: %s\n", e)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
