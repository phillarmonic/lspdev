package cli

import (
	"errors"
	"flag"
	"os"

	appdiff "github.com/phillarmonic/lspdev/internal/app/diff"
	appsnap "github.com/phillarmonic/lspdev/internal/app/snapshot"
	"github.com/phillarmonic/lspdev/internal/diff"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/render"
	"github.com/phillarmonic/lspdev/internal/snapshot"
)

func init() {
	Register(Command{
		Name:    "diff",
		Summary: "Compare a snapshot with another, or with a live server, and exit 40 when the interface changed",
		Run:     runDiff,
	})
}

func runDiff(env *Env) error {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	var tf targetFlags
	tf.register(fs)
	failOn := fs.String("fail-on", "additive", "the least severity that fails: metadata, additive, or breaking")
	var ignore stringList
	fs.Var(&ignore, "ignore", "a JSON pointer whose changes never fail, such as /capabilities/experimental (repeatable)")
	serverVersion := fs.Bool("server-version", false, "also compare serverInfo.version, which is ignored by default")
	st := settleFlags(fs)
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "diff [flags] BASE [HEAD | -- server argv...]")
	}
	if err != nil {
		return err
	}
	sev, err := diff.ParseSeverity(*failOn)
	if err != nil {
		return errclass.Usage{Msg: err.Error()}
	}
	if len(pos) == 0 || len(pos) > 2 {
		return errclass.Usage{Msg: "diff takes a baseline snapshot, then a second snapshot or a server command after --"}
	}
	base, err := snapshot.ReadFile(pos[0])
	if err != nil {
		return err
	}
	head, headName, err := diffHead(&tf, pos, argv, base, *st)
	if err != nil {
		return err
	}
	r, err := appdiff.Run(pos[0], base, headName, head, diff.Options{ServerVersion: *serverVersion}, diff.Policy{FailOn: sev, Ignore: ignore})
	if env.Global.Format == FormatJSON {
		var werr error
		if err == nil {
			werr = render.SuccessJSON(env.Stdout, "diff", r)
		} else {
			werr = render.FailureResultJSON(env.Stdout, "diff", err, r)
			err = errclass.Rendered{Err: err}
		}
		if werr != nil {
			return errclass.Internal{Err: werr}
		}
		return err
	}
	if werr := appdiff.Human(env.Stdout, r); werr != nil {
		return errclass.Internal{Err: werr}
	}
	return err
}

// diffHead reads the second snapshot, or captures one from the server
// the flags or argv name, as the same LSP version and client profile as
// the baseline unless the flags say otherwise.
func diffHead(tf *targetFlags, pos, argv []string, base *snapshot.Snapshot, st appsnap.Settle) (*snapshot.Snapshot, string, error) {
	if len(pos) == 2 {
		if len(argv) > 0 {
			return nil, "", errclass.Usage{Msg: "give a second snapshot or a server command after --, not both"}
		}
		s, err := snapshot.ReadFile(pos[1])
		return s, pos[1], err
	}
	t, timeout, err := tf.target(argv)
	if err != nil {
		return nil, "", err
	}
	if t.Spec == "" {
		t.Spec = base.Spec
	}
	if t.Client == "" {
		t.Client = base.Client
	}
	ctx, cancel := commandContext(timeout)
	defer cancel()
	s, err := appsnap.Capture(ctx, t, st)
	return s, "live server", err
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
