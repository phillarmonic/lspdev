package cli

import (
	"encoding/json/jsontext"
	"errors"
	"flag"
	"io"

	"github.com/phillarmonic/lspdev/internal/app/request"
	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

func init() {
	Register(Command{
		Name:    "request",
		Summary: "Send one LSP request and print the result",
		Run:     runRequest,
	})
}

// stringList is a repeatable string flag.
type stringList []string

func (s *stringList) String() string     { return "" }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

func runRequest(env *Env) error {
	fs := flag.NewFlagSet("request", flag.ContinueOnError)
	var tf targetFlags
	tf.register(fs)
	at := fs.String("at", "", "FILE:LINE:COL, FILE:LINE:COL-LINE:COL, or FILE#MARKER to fill textDocument and position or range")
	params := fs.String("params", "", "JSON params; merged over what --at fills in")
	language := fs.String("language", "", "languageId for opened files (default: the file extension)")
	var opens stringList
	fs.Var(&opens, "open", "open this file before the request (repeatable)")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "request [flags] METHOD [-- server argv...]")
	}
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errclass.Usage{Msg: "request takes one METHOD, such as textDocument/definition"}
	}
	var raw jsontext.Value
	if *params != "" {
		if raw = jsontext.Value(*params); !raw.IsValid() {
			return errclass.Usage{Msg: "--params is not valid JSON"}
		}
	}
	var loc *request.Location
	if *at != "" {
		l, perr := request.ParseLocation(*at)
		if perr != nil {
			return perr
		}
		loc = &l
	}
	docs, target, err := loadDocs(opens, loc, *language)
	if err != nil {
		return err
	}
	t, timeout, err := tf.target(argv)
	if err != nil {
		return err
	}
	ctx, cancel := commandContext(timeout)
	defer cancel()
	return withSession(env, "request", t, ctx, func(s *session.Session) (any, func(io.Writer) error, error) {
		for _, d := range docs {
			if err := d.Open(ctx, s.Client); err != nil {
				return nil, nil, err
			}
		}
		res, err := request.Send(ctx, s.Client, pos[0], raw, target, loc)
		return res, func(w io.Writer) error { return request.HumanJSON(w, res) }, err
	})
}

// loadDocs reads the --open files and the --at file, once each, and
// returns them in order with the document --at points into.
func loadDocs(opens []string, loc *request.Location, language string) ([]*request.Doc, *request.Doc, error) {
	var docs []*request.Doc
	var target *request.Doc
	for _, path := range opens {
		d, err := request.LoadDoc(path, language, loc != nil && loc.Marker != "" && path == loc.File)
		if err != nil {
			return nil, nil, err
		}
		docs = append(docs, d)
		if loc != nil && path == loc.File {
			target = d
		}
	}
	if loc != nil && target == nil {
		d, err := request.LoadDoc(loc.File, language, loc.Marker != "")
		if err != nil {
			return nil, nil, err
		}
		docs, target = append(docs, d), d
	}
	return docs, target, nil
}
