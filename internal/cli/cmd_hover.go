package cli

import (
	"errors"
	"flag"
	"io"

	"github.com/phillarmonic/lspdev/internal/app/request"
	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

func init() {
	Register(Command{
		Name:    "hover",
		Summary: "Print the hover at a position",
		Run:     runHover,
	})
}

func runHover(env *Env) error {
	fs := flag.NewFlagSet("hover", flag.ContinueOnError)
	var tf targetFlags
	tf.register(fs)
	language := fs.String("language", "", "languageId for the file (default: the file extension)")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "hover [flags] FILE:LINE:COL|FILE#MARKER [-- server argv...]")
	}
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errclass.Usage{Msg: "hover takes one location, FILE:LINE:COL or FILE#MARKER"}
	}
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
	return withSession(env, "hover", t, ctx, func(s *session.Session) (any, func(io.Writer) error, error) {
		if err := doc.Open(ctx, s.Client); err != nil {
			return nil, nil, err
		}
		h, err := request.Hover(ctx, s.Client, doc, loc)
		return h, func(w io.Writer) error { return request.HumanHover(w, h) }, err
	})
}
