package cli

import (
	"context"
	"errors"
	"flag"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	appcheck "github.com/phillarmonic/lspdev/internal/app/check"
	apptest "github.com/phillarmonic/lspdev/internal/app/test"
	appwatch "github.com/phillarmonic/lspdev/internal/app/watch"
	"github.com/phillarmonic/lspdev/internal/buildrun"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/watch"
)

func init() {
	Register(Command{
		Name:    "watch",
		Summary: "Rebuild a server when its sources change and rerun suites or check on every good build",
		Run: func(env *Env) error {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return runWatch(ctx, env)
		},
	})
}

// watchFlags are lspdev watch's own flags.
type watchFlags struct {
	build, artifact, check  string
	roots, include, exclude stringList
	buildTimeout, debounce  time.Duration
}

func runWatch(ctx context.Context, env *Env) error {
	fs := flag.NewFlagSet("watch", flag.ContinueOnError)
	tf := targetFlags{matrix: true}
	tf.register(fs)
	var wf watchFlags
	fs.StringVar(&wf.build, "build", "", "build command, split on spaces and run without a shell; {out} is where it writes the binary")
	fs.StringVar(&wf.artifact, "artifact", "", "the binary the server command runs; a build replaces it only when it succeeds")
	fs.DurationVar(&wf.buildTimeout, "build-timeout", 5*time.Minute, "stop a build that runs longer than this")
	fs.StringVar(&wf.check, "check", "", "run lspdev check on this workspace after every good build")
	fs.Var(&wf.roots, "watch", "directory to watch (repeatable, default .)")
	fs.Var(&wf.include, "include", "only changes to paths matching this glob trigger a build (repeatable)")
	fs.Var(&wf.exclude, "exclude", "ignore paths matching this glob, replacing the defaults (repeatable)")
	fs.DurationVar(&wf.debounce, "debounce", watch.DefaultDebounce, "wait this long after the last change before building")
	suites, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "watch [flags] [SUITE...] -- server argv...")
	}
	if err != nil {
		return err
	}
	sess, loop, closeSource, err := wf.session(env, &tf, suites, argv)
	if err != nil {
		return err
	}
	defer func() { _ = closeSource() }()
	return sess.Run(ctx, loop)
}

// session builds the watch session and its file loop from the flags.
func (wf *watchFlags) session(env *Env, tf *targetFlags, suites, argv []string) (*appwatch.Session, watch.Loop, func() error, error) {
	var loop watch.Loop
	none := func() error { return nil }
	if len(suites) == 0 && wf.check == "" {
		return nil, loop, none, errclass.Usage{Msg: "watch needs something to run: name suites, or a workspace with --check"}
	}
	if wf.artifact != "" && !strings.Contains(wf.build, buildrun.OutPlaceholder) {
		return nil, loop, none, errclass.Usage{Msg: "with --artifact, --build must write to " + buildrun.OutPlaceholder + ", so a failed build never replaces the last good binary"}
	}
	t, timeout, err := tf.target(argv)
	if err != nil {
		return nil, loop, none, err
	}
	if tf.timeout == 0 && timeout == DefaultTimeout {
		timeout = testTimeout
	}
	sess := &appwatch.Session{Out: env.Stderr, Artifact: wf.artifact}
	if wf.build != "" {
		spec := buildrun.Spec{Argv: strings.Fields(wf.build), Artifact: wf.artifact, Timeout: wf.buildTimeout}
		sess.Build = func(ctx context.Context) buildrun.Result { return buildrun.Run(ctx, spec) }
	}
	if len(suites) > 0 {
		files, eerr := apptest.Expand(suites)
		if eerr != nil {
			return nil, loop, none, eerr
		}
		opts := runner.Options{Target: &t, Specs: tf.specs, Clients: tf.clients}
		sess.Suites = func(ctx context.Context) (*runner.Result, error) {
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			return apptest.Run(ctx, files, opts)
		}
	}
	if wf.check != "" {
		cells, cerr := tf.cells(t)
		if cerr != nil {
			return nil, loop, none, cerr
		}
		opts := appcheck.Options{Workspace: wf.check}
		sess.Check = func(ctx context.Context) (*appcheck.Result, error) {
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			return appcheck.Run(ctx, t, cells, opts)
		}
	}
	roots := []string(wf.roots)
	if len(roots) == 0 {
		roots = []string{"."}
	}
	matcher := watch.NewMatcher(wf.include, wf.exclude)
	src, err := watch.OpenFS(roots, matcher)
	if err != nil {
		return nil, loop, none, errclass.Usage{Msg: "watch: " + err.Error()}
	}
	loop = watch.Loop{Source: src, Matcher: matcher, Debounce: wf.debounce, Skip: map[string]bool{}}
	if wf.artifact != "" {
		// Promoting a build must not look like a change to build again.
		abs, aerr := filepath.Abs(wf.artifact)
		if aerr == nil {
			loop.Skip[abs] = true
			loop.Skip[abs+".next"] = true
		}
	}
	return sess, loop, src.Close, nil
}
