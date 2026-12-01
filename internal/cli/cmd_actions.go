package cli

import (
	"errors"
	"flag"
	"io"

	"github.com/phillarmonic/lspdev/internal/app/request"
	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/diagstore"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

func init() {
	Register(Command{
		Name:    "actions",
		Summary: "List code actions at a range, and apply one",
		Run:     runActions,
	})
}

func runActions(env *Env) error {
	fs := flag.NewFlagSet("actions", flag.ContinueOnError)
	var tf targetFlags
	tf.register(fs)
	language := fs.String("language", "", "languageId for the file (default: the file extension)")
	var opts request.ActionsOptions
	var kinds stringList
	fs.Var(&kinds, "kind", "only ask for this code action kind, such as quickfix (repeatable)")
	fs.StringVar(&opts.Apply, "apply", "", "apply the action with this 1-based index or exact title")
	fs.BoolVar(&opts.Diff, "diff", false, "with --apply, print a unified diff of what changed")
	fs.DurationVar(&opts.Quiet, "quiet", diagstore.DefaultQuiet, "wait for diagnostics to settle this long before asking")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "actions [flags] LOCATION [-- server argv...]")
	}
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errclass.Usage{Msg: "actions takes one location, FILE:LINE:COL[-LINE:COL] or FILE#MARKER"}
	}
	if opts.Diff && opts.Apply == "" {
		return errclass.Usage{Msg: "--diff needs --apply"}
	}
	opts.Kinds = kinds
	loc, err := request.ParseLocation(pos[0])
	if err != nil {
		return err
	}
	doc, err := request.LoadDoc(loc.File, *language, loc.Marker != "")
	if err != nil {
		return err
	}
	t, timeout, err := tf.target(argv)
	if err != nil {
		return err
	}
	ctx, cancel := commandContext(timeout)
	defer cancel()
	return withSession(env, "actions", t, ctx, func(s *session.Session) (any, func(io.Writer) error, error) {
		r, err := request.Actions(ctx, s.Client, doc, loc, opts)
		return r, func(w io.Writer) error { return request.HumanActions(w, r) }, err
	})
}
