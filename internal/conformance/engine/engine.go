package engine

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// Versions are the LSP versions rules can be judged against.
var Versions = []string{"3.17", "3.18"}

// Options configure an engine.
type Options struct {
	// Registry supplies the rules; nil means Default.
	Registry *Registry
	// Keep, when set, drops every violation it returns false for, before
	// suppression counts it. A proxy uses it to judge only the shape of
	// what the editor sends.
	Keep func(Violation) bool
	// OnViolation, when set, is called with each violation the moment it
	// is recorded, under the engine's lock, so it must not call back in.
	OnViolation func(Violation)
	// Version is the LSP version to judge against; empty means 3.17.
	Version string
	// Allow lists rule IDs whose violations are counted as suppressed
	// instead of reported.
	Allow []string
	// Suppress silences rules for matching documents.
	Suppress []Suppression
	// Local is the side whose connection the tap is on: Outbound frames
	// come from it. Zero means Client, as for lspdev's own client.
	Local Side
	// Strict makes rules that tolerate extras by default, such as unknown
	// members in a message, treat them as errors.
	Strict bool
}

// Engine runs rules over one session. It is safe for concurrent use: a
// connection's tap runs on both its reading and writing goroutines.
type Engine struct {
	session    *Session
	rules      []Rule
	violations []Violation
	ruleErrors []string
	suppress   []Suppression
	opts       Options
	suppressed int
	mu         sync.Mutex
	finished   bool
}

// New makes an engine with fresh rules for opts.Version. An unknown
// version or an allow-listed ID that names no rule is a usage error.
func New(opts Options) (*Engine, error) {
	if opts.Version == "" {
		opts.Version = "3.17"
	}
	if !slices.Contains(Versions, opts.Version) {
		return nil, errclass.Usage{Msg: fmt.Sprintf("LSP version %q has no conformance rules; use %s", opts.Version, strings.Join(Versions, " or "))}
	}
	if opts.Registry == nil {
		opts.Registry = Default
	}
	if opts.Local == 0 {
		opts.Local = Client
	}
	known := map[string]bool{}
	for _, m := range opts.Registry.Metas("") {
		known[m.ID] = true
	}
	e := &Engine{opts: opts, session: newSession(opts.Version, opts.Strict), rules: opts.Registry.instantiate(opts.Version)}
	for _, id := range opts.Allow {
		if !known[id] {
			return nil, errclass.Usage{Msg: fmt.Sprintf("allow-list names unknown rule %q", id)}
		}
		e.suppress = append(e.suppress, Suppression{Rule: id})
	}
	e.suppress = append(e.suppress, opts.Suppress...)
	return e, nil
}

// Tap returns a jsonrpc tap that feeds the engine.
func (e *Engine) Tap() jsonrpc.Tap { return e.Observe }

// Rules lists the rules this engine runs, sorted by ID.
func (e *Engine) Rules() []Meta {
	out := make([]Meta, len(e.rules))
	for i, r := range e.rules {
		out[i] = r.Meta()
	}
	return out
}

// Observe judges one frame. Frames after Report are ignored.
func (e *Engine) Observe(ev jsonrpc.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.finished {
		return
	}
	from := e.opts.Local
	if ev.Direction == jsonrpc.Inbound {
		from = from.Other()
	}
	o := &Observation{Event: ev, Message: ev.Message, From: from, Session: e.session}
	if m := ev.Message; m != nil {
		o.Method = m.Method
		if p, ok := e.session.update(m, from, ev.Seq); ok {
			o.Request, o.RequestSeq, o.Method, o.Cancelled = p.Request, p.Seq, p.Request.Method, p.Cancelled
		}
	}
	for _, r := range e.rules {
		meta := r.Meta()
		o.sink = func(v Violation) { e.record(meta, v) }
		e.guard(meta, func() { r.Check(o) })
	}
}

// ObserveExit records the server process's exit code, for rules about
// how the server ends. Call it before Report.
func (e *Engine) ObserveExit(code int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.session.ExitCode = &code
}

// Violations returns the violations recorded so far, in the order they
// were found, without running the finishing rules. A runner uses it to
// tell which violations one step caused while the session goes on.
func (e *Engine) Violations() []Violation {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.violations)
}

// Report runs the finishing rules once and returns what the session
// earned. Later calls return the same report.
func (e *Engine) Report() *Report {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.finished {
		e.finished = true
		for _, r := range e.rules {
			if fin, ok := r.(Finisher); ok {
				meta := r.Meta()
				f := &Finish{Session: e.session, sink: func(v Violation) { e.record(meta, v) }}
				e.guard(meta, func() { fin.Finish(f) })
			}
		}
	}
	rep := &Report{Spec: e.opts.Version, Violations: slices.Clone(e.violations), Suppressed: e.suppressed, RuleErrors: slices.Clone(e.ruleErrors)}
	if rep.Violations == nil {
		rep.Violations = []Violation{}
	}
	for _, r := range e.rules {
		rep.Rules = append(rep.Rules, r.Meta().ID)
	}
	if rep.Rules == nil {
		rep.Rules = []string{}
	}
	for _, v := range rep.Violations {
		rep.Counts.add(v.Severity)
	}
	return rep
}

// record fills in the rule's citation and keeps or suppresses v.
func (e *Engine) record(m Meta, v Violation) {
	v.Rule, v.Title, v.Severity = m.ID, m.Title, m.Severity
	v.Spec, v.Section, v.Citation = e.opts.Version, m.Section, m.Citation(e.opts.Version)
	for _, id := range m.Requirements {
		if strings.HasPrefix(id, e.opts.Version+"/") {
			v.Requirements = append(v.Requirements, id)
		}
	}
	if e.opts.Keep != nil && !e.opts.Keep(v) {
		return
	}
	if slices.ContainsFunc(e.suppress, func(s Suppression) bool { return s.matches(v) }) {
		e.suppressed++
		return
	}
	e.violations = append(e.violations, v)
	if e.opts.OnViolation != nil {
		e.opts.OnViolation(v)
	}
}

// guard keeps a panicking rule from taking down the connection's
// goroutine; the panic becomes a rule error in the report.
func (e *Engine) guard(m Meta, fn func()) {
	defer func() {
		if p := recover(); p != nil {
			e.ruleErrors = append(e.ruleErrors, fmt.Sprintf("%s panicked: %v", m.ID, p))
		}
	}()
	fn()
}
