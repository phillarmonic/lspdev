package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/fuzz"
	"github.com/phillarmonic/lspdev/internal/render"
	"github.com/phillarmonic/lspdev/internal/scenario/suitefile"
)

func init() {
	Register(Command{
		Name:    "fuzz",
		Summary: "Drive a server with random sessions and shrink whatever breaks it to a reproducer suite",
		Run:     runFuzz,
	})
}

// fuzzResult is the JSON result of fuzz.
type fuzzResult struct {
	*fuzz.Report `json:",inline"`
	// Reproducer is the suite written for a finding.
	Reproducer string `json:"reproducer,omitzero"`
}

func runFuzz(env *Env) error {
	fs := flag.NewFlagSet("fuzz", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	var tf targetFlags
	tf.register(fs)
	seed := fs.Uint64("seed", 0, "seed of the first run; run n uses seed+n (default: from the clock, printed)")
	duration := fs.Duration("duration", fuzz.DefaultDuration, "stop starting runs after this long")
	runs := fs.Int("runs", 0, "stop after this many runs (default: as many as --duration allows)")
	ops := fs.Int("ops", fuzz.DefaultOps, "operations in one run")
	deadline := fs.Duration("deadline", fuzz.DefaultDeadline, "how long a request may go unanswered before it counts as a hang")
	settle := fs.Duration("settle", fuzz.DefaultSettle, "how long diagnostics get to settle at the end of a run")
	ext := fs.String("ext", "", "extension of generated documents (default: the corpus's, else txt)")
	lang := fs.String("language-id", "", "languageId sent in didOpen (default: the extension)")
	corpus := fs.String("corpus", "", "directory of documents to open instead of generated ones")
	out := fs.String("out", "", "where to write the reproducer suite (default: fuzz-SEED.yaml)")
	failOn := fs.String("fail-on", "error", "least severe violation that counts as a finding: error, warning, or info")
	shrinkRuns := fs.Int("shrink-runs", fuzz.DefaultShrinkRuns, "how many runs shrinking may spend")
	var allow stringList
	fs.Var(&allow, "allow", "never count this rule as a finding (repeatable)")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "fuzz [flags] [-- server argv...]")
	}
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return errclass.Usage{Msg: "fuzz takes no arguments; put the server command after --"}
	}
	if !slices.Contains([]string{"error", "warning", "info"}, *failOn) {
		return errclass.Usage{Msg: "--fail-on must be error, warning, or info"}
	}
	if *out != "" && fileExists(*out) {
		return errclass.Usage{Msg: *out + " already exists; fuzz never overwrites a reproducer"}
	}
	t, _, err := tf.target(argv)
	if err != nil {
		return err
	}
	opts := fuzz.Options{
		Seed: *seed, Duration: *duration, Runs: *runs, Ops: *ops, Deadline: *deadline, Settle: *settle,
		LanguageID: *lang, FailOn: engine.Severity(*failOn), Allow: allow, ShrinkRuns: *shrinkRuns,
		Gen: fuzz.GenOptions{Ext: strings.TrimPrefix(*ext, ".")},
	}
	if !flagSet(fs, "seed") {
		opts.Seed = uint64(time.Now().UnixNano()) // #nosec G115 -- any seed will do; it is printed
	}
	if *corpus != "" {
		if opts.Gen.Corpus, err = readCorpus(*corpus); err != nil {
			return err
		}
		if opts.Gen.Ext == "" {
			opts.Gen.Ext = strings.TrimPrefix(filepath.Ext(opts.Gen.Corpus[0].Name), ".")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	rep, err := fuzz.Run(ctx, t, opts)
	if err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	res := fuzzResult{Report: rep}
	if f := rep.Finding; f != nil {
		suite := suitefile.Map{{K: "command", V: suitefile.Flow(argv)}}
		switch {
		case tf.profile != "":
			suite = suitefile.Map{{K: "profile", V: tf.profile}}
		case tf.tcp != "":
			suite = suitefile.Map{{K: "tcp", V: tf.tcp}}
		}
		lid := *lang
		if lid == "" {
			lid = opts.Gen.Ext
		}
		if res.Reproducer, err = writeReproducer(*out, f, fuzz.SuiteOptions{
			Target: suite, Spec: t.Spec, Client: t.Client, LanguageID: lid, FailOn: opts.FailOn,
		}); err != nil {
			return err
		}
		err = findingError(f)
	}
	if env.Global.Format == FormatJSON {
		var werr error
		if err == nil {
			werr = render.SuccessJSON(env.Stdout, "fuzz", res)
		} else {
			werr = render.FailureResultJSON(env.Stdout, "fuzz", err, res)
			err = errclass.Rendered{Err: err}
		}
		if werr != nil {
			return errclass.Internal{Err: werr}
		}
		return err
	}
	if werr := humanFuzz(env.Stdout, res); werr != nil {
		return errclass.Internal{Err: werr}
	}
	return err
}

// findingError is the exit class of a finding: a violation is a protocol
// error, anything else a broken fuzz invariant.
func findingError(f *fuzz.Finding) error {
	msg := fmt.Errorf("fuzz found a %s: %s", f.Kind, f.Detail)
	if f.Kind == fuzz.Violation {
		return errclass.Protocol{Err: msg}
	}
	return errclass.Assertion{Err: msg}
}

func writeReproducer(path string, f *fuzz.Finding, opts fuzz.SuiteOptions) (string, error) {
	if path == "" {
		path = fmt.Sprintf("fuzz-%d.yaml", f.Seed)
	}
	b, err := fuzz.Reproducer(f, opts)
	if err != nil {
		return "", errclass.Internal{Err: err}
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- the user names the reproducer file
	if err != nil {
		return "", errclass.Usage{Err: err, Msg: "reproducer"}
	}
	if _, err = file.Write(b); err != nil {
		_ = file.Close()
		return "", errclass.Internal{Err: err}
	}
	if err = file.Close(); err != nil {
		return "", errclass.Internal{Err: err}
	}
	return path, nil
}

func readCorpus(dir string) ([]fuzz.Doc, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, errclass.Usage{Err: err, Msg: "corpus"}
	}
	var docs []fuzz.Doc
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		b, rerr := os.ReadFile(filepath.Join(dir, e.Name())) // #nosec G304 -- files in the corpus the user names
		if rerr != nil {
			return nil, errclass.Usage{Err: rerr, Msg: "corpus"}
		}
		docs = append(docs, fuzz.Doc{Name: e.Name(), Text: string(b)})
	}
	if len(docs) == 0 {
		return nil, errclass.Usage{Msg: dir + " holds no documents"}
	}
	return docs, nil
}

func flagSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

func humanFuzz(w io.Writer, r fuzzResult) error {
	_, err := fmt.Fprintf(w, "fuzzed with seed %d: %d runs, %d operations in %.1fs\n", r.Seed, r.Runs, r.Ops, r.ElapsedMS/1000)
	f := r.Finding
	if err != nil || f == nil {
		if err == nil {
			_, err = fmt.Fprintln(w, "nothing found")
		}
		return err
	}
	what := f.Kind
	if f.Rule != "" {
		what += " (" + f.Rule + ")"
	}
	_, err = fmt.Fprintf(w, "found a %s in run %d after %d operations: %s\nshrunk to %d operations in %d runs: wrote %s\nrun it again with --seed %d --runs 1, or: lspdev test %s\n",
		what, f.Run, f.Found, f.Detail, len(f.Ops), f.ShrinkRuns, r.Reproducer, f.Seed, r.Reproducer)
	return err
}
