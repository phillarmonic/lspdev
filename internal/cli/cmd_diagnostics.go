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
		Name:    "diagnostics",
		Summary: "Open files and print the diagnostics the server reports",
		Run:     runDiagnostics,
	})
}

func runDiagnostics(env *Env) error {
	fs := flag.NewFlagSet("diagnostics", flag.ContinueOnError)
	var tf targetFlags
	tf.register(fs)
	language := fs.String("language", "", "languageId for the files (default: each file's extension)")
	pull := fs.Bool("pull", false, "ask with textDocument/diagnostic instead of waiting for pushed diagnostics")
	quiet := fs.Duration("quiet", diagstore.DefaultQuiet, "pushed diagnostics count as settled after this long without changes")
	files, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "diagnostics [flags] FILE... [-- server argv...]")
	}
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errclass.Usage{Msg: "diagnostics needs at least one FILE"}
	}
	docs := make([]*request.Doc, 0, len(files))
	for _, f := range files {
		d, lerr := request.LoadDoc(f, *language, false)
		if lerr != nil {
			return lerr
		}
		docs = append(docs, d)
	}
	t, timeout, err := tf.target(argv)
	if err != nil {
		return err
	}
	ctx, cancel := commandContext(timeout)
	defer cancel()
	return withSession(env, "diagnostics", t, ctx, func(s *session.Session) (any, func(io.Writer) error, error) {
		out, err := request.Diagnostics(ctx, s.Client, docs, *pull, *quiet)
		enc := s.Client.Encoding()
		return out, func(w io.Writer) error { return request.HumanDiagnostics(w, out, enc) }, err
	})
}
