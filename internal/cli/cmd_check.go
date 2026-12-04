package cli

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/check"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all" // register every rule family
	"github.com/phillarmonic/lspdev/internal/diagstore"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/render"
	"github.com/phillarmonic/lspdev/internal/version"
)

// checkTimeout bounds a whole check when nothing else does: it sends far
// more requests than any other command.
const checkTimeout = 2 * time.Minute

func init() {
	Register(Command{
		Name:    "check",
		Summary: "Probe every advertised capability and report conformance violations",
		Run:     runCheck,
	})
}

func runCheck(env *Env) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	tf := targetFlags{matrix: true}
	tf.register(fs)
	var opts check.Options
	var include, allow stringList
	fs.StringVar(&opts.Workspace, "workspace", ".", "directory whose files are opened; also the workspace root")
	fs.Var(&include, "include", "only open files whose name or relative path matches this glob (repeatable)")
	fs.Var(&allow, "allow", "count this rule's violations as suppressed (repeatable)")
	fs.IntVar(&opts.MaxFiles, "max-files", check.DefaultMaxFiles, "open at most this many files")
	fs.IntVar(&opts.Identifiers, "identifiers", 3, "identifiers to sample in each file")
	fs.Uint64Var(&opts.Seed, "seed", 0, "pick sampled identifiers pseudo-randomly with this seed; 0 spreads them evenly")
	fs.DurationVar(&opts.RequestTimeout, "request-timeout", check.DefaultRequestTimeout, "bound each probe request")
	fs.DurationVar(&opts.Quiet, "quiet", diagstore.DefaultQuiet, "wait for diagnostics to stay unchanged this long after the files open")
	fs.BoolVar(&opts.NoCommands, "no-commands", false, "never send workspace/executeCommand")
	fs.BoolVar(&opts.Strict, "strict", false, "treat members the metaModel does not declare as errors")
	failOn := fs.String("fail-on", "error", "lowest severity that fails the check: error, warning, or info")
	format := fs.String("format", "", "output: text, json, or sarif (default: the global --format)")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "check [flags] [-- server argv...]")
	}
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return errclass.Usage{Msg: "check takes no arguments; name the files with --workspace and put the server command after --"}
	}
	switch engine.Severity(*failOn) {
	case engine.SeverityError, engine.SeverityWarning, engine.SeverityInfo:
		opts.FailOn = engine.Severity(*failOn)
	default:
		return errclass.Usage{Msg: "--fail-on must be error, warning, or info"}
	}
	out, err := checkFormat(*format, env.Global.Format)
	if err != nil {
		return err
	}
	opts.Include, opts.Allow = include, allow
	t, timeout, err := tf.target(argv)
	if err != nil {
		return err
	}
	if opts.Workspace, err = checkWorkspace(fs, opts.Workspace, t.Root); err != nil {
		return err
	}
	cells, err := tf.cells(t)
	if err != nil {
		return err
	}
	if tf.timeout == 0 && timeout == DefaultTimeout {
		timeout = checkTimeout
	}
	ctx, cancel := commandContext(timeout)
	defer cancel()
	r, err := check.Run(ctx, t, cells, opts)
	if r == nil {
		return err
	}
	return writeCheck(env, out, r, err)
}

// checkWorkspace picks the directory check opens files from. check's
// workspace is also its root, so a root from --root or the profile stands
// in for an absent --workspace, and two that name different directories
// are refused. A profile's root is resolved to an absolute path against
// its config file, so both sides are compared as absolute paths: the same
// directory spelt two ways is one directory.
func checkWorkspace(fs *flag.FlagSet, workspace, root string) (string, error) {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "workspace" })
	switch {
	case root == "":
		return workspace, nil
	case !set:
		return root, nil
	}
	w, r := absPath(workspace), absPath(root)
	if sameDir(w, r) {
		return workspace, nil
	}
	return "", errclass.Usage{Msg: fmt.Sprintf("check opens files from its workspace root: --workspace names %s, and the root names %s; give one, or point both at the same directory", w, r)}
}

// absPath makes a directory absolute for comparison; a path that cannot be
// made absolute is compared as it is.
func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}

// sameDir reports whether two absolute paths name the same directory,
// resolving symlinks such as macOS's /tmp.
func sameDir(a, b string) bool {
	if a == b {
		return true
	}
	ra, aerr := filepath.EvalSymlinks(a)
	rb, berr := filepath.EvalSymlinks(b)
	return aerr == nil && berr == nil && ra == rb
}

// checkFormat resolves check's own --format over the global one.
func checkFormat(local string, global Format) (string, error) {
	switch local {
	case "":
		if global == FormatJSON {
			return "json", nil
		}
		return "text", nil
	case "text", "human":
		return "text", nil
	case "json", "sarif":
		return local, nil
	}
	return "", errclass.Usage{Msg: "--format must be text, json, or sarif"}
}

// writeCheck prints the result in every case, failing or not: the
// result is what explains the failure. JSON and SARIF documents carry the
// exit class, so the error is marked as already rendered.
func writeCheck(env *Env, format string, r *check.Result, err error) error {
	var werr error
	switch format {
	case "json":
		if err == nil {
			werr = render.SuccessJSON(env.Stdout, "check", r)
		} else {
			werr = render.FailureResultJSON(env.Stdout, "check", err, r)
		}
	case "sarif":
		werr = r.SARIF(version.Current().Version).Write(env.Stdout)
	default:
		werr = check.Human(env.Stdout, r)
	}
	if werr != nil {
		return errclass.Internal{Err: werr}
	}
	if err != nil && format != "text" {
		return errclass.Rendered{Err: err}
	}
	return err
}
