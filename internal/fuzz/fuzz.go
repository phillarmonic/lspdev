package fuzz

import (
	"context"
	"strings"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
)

// Defaults for the zero Options.
const (
	DefaultDuration   = 30 * time.Second
	DefaultOps        = 200
	DefaultDeadline   = 5 * time.Second
	DefaultSettle     = 2 * time.Second
	DefaultShrinkRuns = 200
)

// Options tune a fuzz run.
type Options struct {
	// LanguageID is sent in didOpen. Default: the extension.
	LanguageID string
	// FailOn is the least severe violation that counts as a finding.
	// Default error.
	FailOn engine.Severity
	Allow  []string
	Gen    GenOptions
	// Seed starts the first run; run n uses Seed+n.
	Seed uint64
	// Duration bounds the runs, not the shrinking. Default 30s.
	Duration time.Duration
	// Runs, when set, stops after this many runs.
	Runs int
	// Ops is how many operations one run has. Default 200.
	Ops int
	// Deadline is how long a request may go unanswered. Default 5s.
	Deadline time.Duration
	// Settle is how long diagnostics get to settle at the end of a run.
	// Default 2s.
	Settle time.Duration
	// ShrinkRuns bounds the runs shrinking may spend. Default 200.
	ShrinkRuns int
}

func (o *Options) defaults() {
	if o.Duration <= 0 {
		o.Duration = DefaultDuration
	}
	if o.Ops <= 0 {
		o.Ops = DefaultOps
	}
	if o.Deadline <= 0 {
		o.Deadline = DefaultDeadline
	}
	if o.Settle <= 0 {
		o.Settle = DefaultSettle
	}
	if o.ShrinkRuns <= 0 {
		o.ShrinkRuns = DefaultShrinkRuns
	}
	if o.FailOn == "" {
		o.FailOn = engine.SeverityError
	}
	if o.Gen.Ext == "" {
		o.Gen.Ext = "txt"
	}
}

// Finding is what a run found, with the shortest session that still
// finds it.
type Finding struct {
	// Codes are the error codes requests were answered with in the
	// shrunk session, by operation index.
	Codes  map[int]int64 `json:"-"`
	Kind   string        `json:"kind"`
	Detail string        `json:"detail"`
	Rule   string        `json:"rule,omitzero"`
	// Encoding and Supported are what the server negotiated and
	// advertised, which the reproducer needs to send the same messages.
	Encoding  string   `json:"encoding"`
	Supported []string `json:"-"`
	// Ops is the shrunk session; Op is the operation that showed the
	// finding.
	Ops []Op `json:"ops"`
	// Seed and Run name the run that found it; --seed Seed --runs 1
	// runs it again.
	Seed uint64 `json:"seed"`
	Run  int    `json:"run"`
	// Found is how many operations the run took to find it.
	Found int `json:"found"`
	Op    int `json:"op"`
	// ShrinkRuns is how many runs shrinking spent.
	ShrinkRuns int `json:"shrinkRuns"`
}

// Report is a whole fuzz run.
type Report struct {
	Finding *Finding `json:"finding,omitzero"`
	Seed    uint64   `json:"seed"`
	Runs    int      `json:"runs"`
	// Ops counts operations sent over every run.
	Ops       int     `json:"ops"`
	ElapsedMS float64 `json:"elapsedMs"`
}

type fuzzer struct {
	lang   string
	target session.Target
	opts   Options
}

// Run fuzzes the target until a run finds something, the runs are used
// up, or the duration passes. The error is set when the server cannot be
// started; a finding is in the report, not the error.
func Run(ctx context.Context, target session.Target, opts Options) (*Report, error) {
	opts.defaults()
	f := &fuzzer{target: target, opts: opts, lang: opts.LanguageID}
	if f.lang == "" {
		f.lang = strings.TrimPrefix(opts.Gen.Ext, ".")
	}
	start := time.Now()
	rep := &Report{Seed: opts.Seed}
	defer func() { rep.ElapsedMS = float64(time.Since(start).Microseconds()) / 1000 }()
	for n := 0; ctx.Err() == nil; n++ {
		if opts.Runs > 0 && n >= opts.Runs || opts.Runs == 0 && time.Since(start) >= opts.Duration {
			break
		}
		seed := opts.Seed + uint64(n) // #nosec G115 -- n counts up from zero
		ops := Generate(seed, opts.Ops, opts.Gen)
		res, err := f.execute(ctx, ops)
		if err != nil {
			return rep, err
		}
		rep.Runs++
		rep.Ops += res.executed
		if res.found != nil {
			rep.Finding = f.shrink(ctx, ops, res)
			rep.Finding.Seed, rep.Finding.Run = seed, n
			return rep, nil
		}
	}
	return rep, ctx.Err()
}

// shrink cuts the session to the operation that found the outcome, then
// removes ever smaller chunks while the same kind of finding, and the
// same rule, still shows: delta debugging.
func (f *fuzzer) shrink(ctx context.Context, ops []Op, first *runResult) *Finding {
	want := first.found
	best, bestRes := ops, first
	runs := 0
	try := func(c []Op) bool {
		if runs >= f.opts.ShrinkRuns || ctx.Err() != nil {
			return false
		}
		runs++
		res, err := f.execute(ctx, c)
		if err != nil || res.found == nil || res.found.kind != want.kind || res.found.rule != want.rule {
			return false
		}
		best, bestRes = c, res
		return true
	}
	try(ops[:want.op+1])
	for n := 2; len(best) >= 2; {
		size := (len(best) + n - 1) / n
		reduced := false
		for i := 0; i < len(best); i += size {
			rest := append(append([]Op{}, best[:i]...), best[min(i+size, len(best)):]...)
			if len(rest) > 0 && try(rest) {
				n, reduced = max(n-1, 2), true
				break
			}
		}
		if !reduced {
			if n >= len(best) || runs >= f.opts.ShrinkRuns {
				break
			}
			n = min(2*n, len(best))
		}
	}
	return &Finding{
		Kind: bestRes.found.kind, Detail: bestRes.found.detail, Rule: bestRes.found.rule,
		Ops: best, Op: bestRes.found.op, Found: want.op + 1,
		Encoding: bestRes.encoding, Supported: bestRes.supported, Codes: bestRes.codes,
		ShrinkRuns: runs,
	}
}
