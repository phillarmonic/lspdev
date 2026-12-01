package cli

// This file is cmd_tests.go, not cmd_test.go: a name ending in _test.go
// would make it a Go test file and keep the command out of the binary.

import (
	"errors"
	"flag"
	"os"
	"regexp"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	apptest "github.com/phillarmonic/lspdev/internal/app/test"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all" // register every rule family
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/render"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
)

// testTimeout bounds a whole test run when --timeout does not; each case
// has its own, smaller timeout.
const testTimeout = 30 * time.Minute

func init() {
	Register(Command{
		Name:    "test",
		Summary: "Run scenario suites against a server and assert on its answers",
		Run:     runTest,
	})
}

func runTest(env *Env) error {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	var opts runner.Options
	var specs, clients stringList
	var configPath, profile, tcp, runExpr, junitPath string
	timeout := testTimeout
	fs.StringVar(&configPath, "config", "", "read profiles from this file instead of the nearest lspdev.toml")
	fs.StringVar(&profile, "profile", "", "run every suite against this lspdev.toml profile instead of its target")
	fs.StringVar(&tcp, "tcp", "", "run every suite against the server listening at host:port")
	fs.Var(&specs, "spec", "LSP version to run, replacing the suites' spec: 3.17, 3.18, or all (repeatable)")
	fs.Var(&clients, "client", "client profile to run as, replacing the suites' client_profiles, or all (repeatable)")
	fs.StringVar(&runExpr, "run", "", "only run the cases whose name matches this regular expression")
	fs.StringVar(&opts.FailOn, "fail-on", "", "replace conformance.fail_on: error, warning, info, or never")
	fs.DurationVar(&opts.CaseTimeout, "case-timeout", 0, "bound each case that sets no timeout (default 30s)")
	fs.DurationVar(&timeout, "timeout", testTimeout, "bound the whole run")
	fs.BoolVar(&opts.Update, "update", false, "write golden files that are missing or differ instead of failing")
	fs.StringVar(&junitPath, "junit", "", "also write a JUnit XML report to this file")
	format := fs.String("format", "", "output: text, json, or junit (default: the global --format)")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "test [flags] SUITE... [-- server argv...]")
	}
	if err != nil {
		return err
	}
	out, err := testFormat(*format, env.Global.Format)
	if err != nil {
		return err
	}
	files, err := apptest.Expand(pos)
	if err != nil {
		return err
	}
	if runExpr != "" {
		if opts.Run, err = regexp.Compile(runExpr); err != nil {
			return errclass.Usage{Err: err, Msg: "--run"}
		}
	}
	opts.Specs, opts.Clients = specs, clients
	switch opts.Target, err = testTarget(argv, configPath, profile, tcp); {
	case errors.Is(err, errNoOverride):
	case err != nil:
		return err
	}
	opts.Profile = func(name string) (session.Target, error) {
		var t session.Target
		var ignored time.Duration
		return t, (&targetFlags{config: configPath, profile: name}).fromConfig(&t, &ignored)
	}
	ctx, cancel := commandContext(timeout)
	defer cancel()
	r, err := apptest.Run(ctx, files, opts)
	if r == nil {
		return err
	}
	if junitPath != "" {
		if werr := writeJUnitFile(junitPath, r); werr != nil {
			return werr
		}
	}
	return writeTest(env, out, r, err)
}

// testTarget is the server that replaces every suite's target, if the
// command line names one.
func testTarget(argv []string, configPath, profile, tcp string) (*session.Target, error) {
	n := 0
	for _, set := range []bool{len(argv) > 0, profile != "", tcp != ""} {
		if set {
			n++
		}
	}
	switch {
	case n > 1:
		return nil, errclass.Usage{Msg: "name the server once: a command after --, --profile, or --tcp"}
	case len(argv) > 0:
		return &session.Target{Argv: argv}, nil
	case tcp != "":
		return &session.Target{Transport: "tcp", Address: tcp}, nil
	case profile != "":
		var t session.Target
		var ignored time.Duration
		if err := (&targetFlags{config: configPath, profile: profile}).fromConfig(&t, &ignored); err != nil {
			return nil, err
		}
		return &t, nil
	}
	return nil, errNoOverride
}

// errNoOverride means the command line names no server, so each suite
// runs against its own target.
var errNoOverride = errors.New("no server override")

func testFormat(local string, global Format) (string, error) {
	switch local {
	case "":
		if global == FormatJSON {
			return "json", nil
		}
		return "text", nil
	case "text", "human":
		return "text", nil
	case "json", "junit":
		return local, nil
	}
	return "", errclass.Usage{Msg: "--format must be text, json, or junit"}
}

func writeJUnitFile(path string, r *runner.Result) error {
	f, err := os.Create(path) // #nosec G304 -- the report path the user named
	if err != nil {
		return errclass.Usage{Err: err, Msg: "--junit"}
	}
	werr := apptest.JUnit(r).Write(f)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return errclass.Internal{Err: werr}
	}
	return nil
}

// writeTest prints the run whether or not it passed: the cases are what
// explain a failure. JSON carries the exit class in its envelope, so the
// error is marked as already rendered.
func writeTest(env *Env, format string, r *runner.Result, err error) error {
	var werr error
	switch format {
	case "json":
		if err == nil {
			werr = render.SuccessJSON(env.Stdout, "test", r)
		} else {
			werr = render.FailureResultJSON(env.Stdout, "test", err, r)
		}
	case "junit":
		werr = apptest.JUnit(r).Write(env.Stdout)
	default:
		werr = r.Human(env.Stdout)
	}
	if werr != nil {
		return errclass.Internal{Err: werr}
	}
	if err != nil && format == "json" {
		return errclass.Rendered{Err: err}
	}
	return err
}
