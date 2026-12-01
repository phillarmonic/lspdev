package cli

import (
	"errors"
	"flag"
	"io"

	"github.com/phillarmonic/lspdev/internal/app/inspect"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

func init() {
	Register(Command{
		Name:    "inspect",
		Summary: "Print the capabilities a server advertises",
		Run:     runInspect,
	})
}

func runInspect(env *Env) error {
	fs := flag.NewFlagSet("inspect", flag.ContinueOnError)
	var tf targetFlags
	tf.register(fs)
	quiet := fs.Duration("quiet", inspect.DefaultQuiet, "wait this long for the server to go quiet after initialized")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "inspect [flags] [-- server argv...]")
	}
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return errclass.Usage{Msg: "inspect takes no arguments; put the server command after --"}
	}
	t, timeout, err := tf.target(argv)
	if err != nil {
		return err
	}
	ctx, cancel := commandContext(timeout)
	defer cancel()
	r, err := inspect.Run(ctx, t, *quiet)
	if r == nil {
		return err
	}
	return emit(env, "inspect", r, func(w io.Writer) error { return inspect.Human(w, r) }, err)
}
