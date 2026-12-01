package cli

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/check"
	"github.com/phillarmonic/lspdev/internal/app/session"
	apptest "github.com/phillarmonic/lspdev/internal/app/test"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/perf"
	"github.com/phillarmonic/lspdev/internal/render"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

func init() {
	Register(Command{
		Name:    "bench",
		Summary: "Measure a server's startup, latency, and memory over a workload, against budgets and a baseline",
		Run:     runBench,
	})
}

// Bench defaults.
const (
	defaultBenchRuns   = 5
	defaultBenchWarmup = 1
	benchTimeout       = 10 * time.Minute
)

// benchResult is the JSON result of bench.
type benchResult struct {
	*perf.Report `json:",inline"`
	Workload     string            `json:"workload"`
	Baseline     string            `json:"baseline,omitzero"`
	Budgets      []perf.Outcome    `json:"budgets"`
	Regressions  []perf.Regression `json:"regressions"`
	Runs         int               `json:"runs"`
	Warmup       int               `json:"warmup"`
	// Failures counts workload runs that failed a test or a check. Bench
	// measures them all the same: correctness is lspdev test's job.
	Failures int `json:"workloadFailures"`
}

// benchWorkload runs the workload once, with every session it opens
// watched by m.
type benchWorkload func(ctx context.Context, m session.Monitor) error

func runBench(env *Env) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	var tf targetFlags
	tf.register(fs)
	runs := fs.Int("runs", defaultBenchRuns, "measured runs of the workload")
	warmup := fs.Int("warmup", defaultBenchWarmup, "unmeasured runs before them")
	workspace := fs.String("workspace", "", "directory check opens files from when no suite is given (default: --root, else .)")
	baseline := fs.String("baseline", "", "compare with the result saved in this file")
	save := fs.String("save-baseline", "", "write this run's result to this file, for a later --baseline")
	threshold := fs.Float64("threshold", perf.DefaultTolerance.Ratio*100, "percent worse than the baseline that counts as a regression")
	noise := fs.Duration("noise", perf.DefaultTolerance.Time, "ignore a slowdown smaller than this, however large in percent")
	var budgetFlags stringList
	fs.Var(&budgetFlags, "budget", "a limit as METRIC[:STAT]=LIMIT, such as textDocument/hover=100ms or peak_rss=512MiB (repeatable)")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "bench [flags] [SUITE...] [-- server argv...]")
	}
	if err != nil {
		return err
	}
	switch {
	case *runs < 1:
		return errclass.Usage{Msg: "--runs must be at least 1"}
	case *warmup < 0:
		return errclass.Usage{Msg: "--warmup cannot be negative"}
	case *threshold < 0:
		return errclass.Usage{Msg: "--threshold cannot be negative"}
	}
	flagBudgets, err := parseBudgetFlags(budgetFlags)
	if err != nil {
		return err
	}
	var base *perf.Report
	if *baseline != "" {
		if base, err = readBaseline(*baseline); err != nil {
			return err
		}
	}
	work, name, suiteBudgets, err := benchWorkloadFor(&tf, pos, argv, *workspace)
	if err != nil {
		return err
	}
	profileBudgets, err := perf.ParseBudgets(tf.budgets, "profile "+tf.profile)
	if err != nil {
		return errclass.Usage{Err: err, Msg: "lspdev.toml budgets"}
	}
	budgets := perf.Merge(profileBudgets, suiteBudgets, flagBudgets)

	timeout := benchTimeout
	if tf.timeout > 0 {
		timeout = tf.timeout
	}
	ctx, cancel := commandContext(timeout)
	defer cancel()
	c := perf.NewCollector()
	res := benchResult{Workload: name, Runs: *runs, Warmup: *warmup, Baseline: *baseline}
	for i := range *warmup + *runs {
		c.Record(i >= *warmup)
		werr := work(ctx, c)
		switch errclass.ExitCode(werr) {
		case 0:
		case errclass.ExitUsage, errclass.ExitConnection, errclass.ExitInternal, errclass.ExitIncomplete:
			return werr
		default:
			res.Failures++
		}
		if ctx.Err() != nil {
			return errclass.Incomplete{Err: fmt.Errorf("bench stopped after %d of %d runs: %w", i, *warmup+*runs, ctx.Err())}
		}
	}
	res.Report = c.Report()
	res.Budgets = perf.Check(res.Report, budgets)
	res.Regressions = []perf.Regression{}
	if base != nil {
		res.Regressions = perf.Compare(base, res.Report, perf.Tolerance{
			Ratio: *threshold / 100, Time: *noise, Bytes: perf.DefaultTolerance.Bytes,
		})
	}
	if *save != "" {
		if err = writeBaseline(*save, res.Report); err != nil {
			return err
		}
	}
	err = budgetError(res)
	if env.Global.Format == FormatJSON {
		var werr error
		if err == nil {
			werr = render.SuccessJSON(env.Stdout, "bench", res)
		} else {
			werr = render.FailureResultJSON(env.Stdout, "bench", err, res)
			err = errclass.Rendered{Err: err}
		}
		if werr != nil {
			return errclass.Internal{Err: werr}
		}
		return err
	}
	if werr := humanBench(env.Stdout, res); werr != nil {
		return errclass.Internal{Err: werr}
	}
	return err
}

// benchWorkloadFor picks the workload: the suites given, or check over a
// workspace. It also returns the suites' budgets.
func benchWorkloadFor(tf *targetFlags, suites, argv []string, workspace string) (benchWorkload, string, []perf.Budget, error) {
	if len(suites) == 0 {
		t, _, err := tf.target(argv)
		if err != nil {
			return nil, "", nil, err
		}
		cells, err := tf.cells(t)
		if err != nil {
			return nil, "", nil, err
		}
		dir := workspace
		if dir == "" {
			dir = cmp.Or(t.Root, ".")
		}
		if t.Root == "" {
			t.Root = dir
		}
		return func(ctx context.Context, m session.Monitor) error {
			t.Monitor = m
			_, err := check.Run(ctx, t, cells, check.Options{Workspace: dir})
			return err
		}, "check", nil, nil
	}
	if workspace != "" {
		return nil, "", nil, errclass.Usage{Msg: "--workspace is for the check workload; a suite brings its own"}
	}
	files, err := apptest.Expand(suites)
	if err != nil {
		return nil, "", nil, err
	}
	var budgets []perf.Budget
	for _, f := range files {
		s, lerr := schema.LoadFile(f)
		if lerr != nil {
			return nil, "", nil, errclass.Usage{Err: lerr, Msg: f}
		}
		bs, berr := perf.ParseBudgets(s.Budgets, f)
		if berr != nil {
			return nil, "", nil, errclass.Usage{Err: berr, Msg: f + " budgets"}
		}
		budgets = perf.Merge(budgets, bs)
	}
	opts := runner.Options{Specs: tf.specs, Clients: tf.clients}
	switch opts.Target, err = benchSuiteTarget(tf, argv); {
	case errors.Is(err, errNoOverride):
	case err != nil:
		return nil, "", nil, err
	}
	opts.Profile = func(name string) (session.Target, error) {
		var t session.Target
		var ignored time.Duration
		return t, (&targetFlags{config: tf.config, profile: name}).fromConfig(&t, &ignored)
	}
	return func(ctx context.Context, m session.Monitor) error {
		opts.Monitor = m
		_, err := apptest.Run(ctx, files, opts)
		return err
	}, "suites", budgets, nil
}

// benchSuiteTarget is the server that replaces every suite's target, if
// the command line names one. A profile's budgets apply to the run.
func benchSuiteTarget(tf *targetFlags, argv []string) (*session.Target, error) {
	if tf.profile == "" || len(argv) > 0 || tf.tcp != "" {
		return testTarget(argv, tf.config, tf.profile, tf.tcp)
	}
	var t session.Target
	var ignored time.Duration
	if err := tf.fromConfig(&t, &ignored); err != nil {
		return nil, err
	}
	return &t, nil
}

func parseBudgetFlags(flags []string) ([]perf.Budget, error) {
	var out []perf.Budget
	for _, f := range flags {
		key, limit, ok := strings.Cut(f, "=")
		if !ok {
			return nil, errclass.Usage{Msg: fmt.Sprintf("--budget %q: write METRIC[:STAT]=LIMIT, such as textDocument/hover=100ms", f)}
		}
		b, err := perf.ParseBudget(key, limit)
		if err != nil {
			return nil, errclass.Usage{Err: err, Msg: "--budget"}
		}
		b.Source = "flag"
		out = perf.Merge(out, []perf.Budget{b})
	}
	return out, nil
}

// readBaseline reads a report saved by --save-baseline, or the JSON
// output of an earlier bench run, envelope and all.
func readBaseline(path string) (*perf.Report, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- the user names the baseline
	if err != nil {
		return nil, errclass.Usage{Err: err, Msg: "baseline"}
	}
	var envelope struct {
		Result jsontext.Value `json:"result"`
	}
	if json.Unmarshal(b, &envelope) == nil && len(envelope.Result) > 0 {
		b = envelope.Result
	}
	var r perf.Report
	if err = json.Unmarshal(b, &r); err != nil || r.Sessions == 0 {
		return nil, errclass.Usage{Err: err, Msg: path + " is not a bench result"}
	}
	return &r, nil
}

func writeBaseline(path string, r *perf.Report) error {
	b, err := json.Marshal(r, jsontext.WithIndent("  "))
	if err != nil {
		return errclass.Internal{Err: err}
	}
	if err = os.WriteFile(path, append(b, '\n'), 0o600); err != nil {
		return errclass.Usage{Err: err, Msg: "--save-baseline"}
	}
	return nil
}

// budgetError is the budget exit class when a budget is exceeded or a
// metric regressed.
func budgetError(r benchResult) error {
	var over []string
	for _, o := range r.Budgets {
		if o.Exceeded {
			over = append(over, outcomeName(o.Metric, o.Stat))
		}
	}
	for _, g := range r.Regressions {
		over = append(over, outcomeName(g.Metric, g.Stat)+" regressed")
	}
	if len(over) == 0 {
		return nil
	}
	return errclass.Budget{Err: errors.New("over budget: " + strings.Join(over, ", "))}
}

func outcomeName(metric, stat string) string {
	if stat == "" {
		return metric
	}
	return metric + " " + stat
}

func humanBench(w io.Writer, r benchResult) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s workload: %d runs after %d warmup, %d sessions", r.Workload, r.Runs, r.Warmup, r.Sessions)
	if r.Failures > 0 {
		fmt.Fprintf(&b, ", %d runs failed their tests", r.Failures)
	}
	b.WriteString("\n")
	row := func(name string, s perf.Summary) {
		if s.Count == 0 {
			return
		}
		fmt.Fprintf(&b, "  %-36s %6d  p50 %8s  p95 %8s  p99 %8s  max %8s\n", name, s.Count,
			fmtMS(s.P50), fmtMS(s.P95), fmtMS(s.P99), fmtMS(s.Max))
	}
	row("startup", r.Startup)
	row("first diagnostics", r.FirstDiagnostics)
	for _, m := range slices.Sorted(maps.Keys(r.Methods)) {
		row(m, r.Methods[m])
	}
	if r.PeakRSS > 0 {
		fmt.Fprintf(&b, "  peak memory %.1f MiB\n", float64(r.PeakRSS)/(1<<20))
	}
	for _, o := range r.Budgets {
		verdict := "ok"
		switch {
		case !o.Measured:
			verdict = "not measured"
		case o.Exceeded:
			verdict = "OVER"
		}
		fmt.Fprintf(&b, "budget %s: %s, limit %s: %s\n", outcomeName(o.Metric, o.Stat), budgetValue(o.Metric, o.ActualValue), budgetValue(o.Metric, o.LimitValue), verdict)
	}
	for _, g := range r.Regressions {
		fmt.Fprintf(&b, "regression %s: %s, baseline %s (%+.0f%%)\n", outcomeName(g.Metric, g.Stat), budgetValue(g.Metric, g.Actual), budgetValue(g.Metric, g.Baseline), g.Change*100)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func fmtMS(d perf.Duration) string {
	return time.Duration(d).Round(10 * time.Microsecond).String()
}

func budgetValue(metric string, v float64) string {
	if metric == perf.MetricPeakRSS {
		return fmt.Sprintf("%.1f MiB", v/(1<<20))
	}
	return fmt.Sprintf("%.2fms", v)
}
