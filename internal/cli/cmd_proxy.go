package cli

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"os/signal"
	"slices"
	"syscall"

	appproxy "github.com/phillarmonic/lspdev/internal/app/proxy"
	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/config"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/proxy"
)

func init() {
	Register(Command{
		Name:    "proxy",
		Summary: "Sit between an editor and a server, recording and checking the session",
		Run:     runProxy,
	})
}

// runProxy never writes to stdout itself: stdout carries the server's
// frames to the editor, so every error is marked rendered and reported
// on stderr only.
func runProxy(env *Env) error {
	err := proxyCommand(env)
	if err != nil && !errclass.IsRendered(err) {
		err = errclass.Rendered{Err: err}
	}
	return err
}

func proxyCommand(env *Env) error {
	fs := flag.NewFlagSet("proxy", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	spec := fs.String("spec", "3.17", "LSP version to judge the session against: 3.17 or 3.18")
	tcp := fs.String("tcp", "", "connect to a server at host:port instead of starting it on stdio")
	listen := fs.Bool("listen", false, "listen and let the server connect to {port}")
	record := fs.String("record", "", "write the session to this recording file as it happens")
	report := fs.String("report", "", "write violations to this file as JSON lines instead of stderr")
	redact := fs.Bool("redact", false, "mask document text in the recording, keeping every position valid")
	strict := fs.Bool("strict", false, "treat members the metaModel does not declare as errors")
	grace := fs.Duration("exit-grace", proxy.DefaultExitGrace, "how long the server gets to exit after the editor hangs up")
	var allow stringList
	fs.Var(&allow, "allow", "count this rule's violations as suppressed (repeatable)")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stderr, fs, "proxy [flags] -- server argv...")
	}
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return errclass.Usage{Msg: "proxy takes no arguments; put the server command after --"}
	}
	t := session.Target{Argv: argv, Spec: *spec}
	switch {
	case !slices.Contains([]string{"3.17", "3.18"}, *spec):
		return errclass.Usage{Msg: "--spec must be 3.17 or 3.18"}
	case *tcp != "" && *listen:
		return errclass.Usage{Msg: "use --tcp or --listen, not both"}
	case *tcp != "":
		t.Transport, t.Address = config.TransportTCP, *tcp
	case *listen:
		t.Transport = config.TransportListen
	}
	if len(argv) == 0 && *tcp == "" {
		return errclass.Usage{Msg: "no server: give its command after --"}
	}
	opts := appproxy.Options{
		Stderr: env.Stderr,
		Allow:  allow,
		Redact: *redact,
		Strict: *strict,
		Proxy:  proxy.Options{ExitGrace: *grace},
	}
	for _, out := range []struct {
		dst  *io.Writer
		path string
	}{{&opts.Record, *record}, {&opts.Report, *report}} {
		if out.path == "" {
			continue
		}
		f, ferr := appproxy.OpenFile(out.path)
		if ferr != nil {
			return ferr
		}
		defer func() { _ = f.Close() }()
		*out.dst = f
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	in := env.Stdin
	if in == nil {
		in = os.Stdin
	}
	_, err = appproxy.Run(ctx, t, in, env.Stdout, opts)
	return err
}
