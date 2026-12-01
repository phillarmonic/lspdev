package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/render"
	"github.com/phillarmonic/lspdev/internal/replay"
)

func init() {
	Register(Command{
		Name:    "replay",
		Summary: "Send a recording's client messages to a server again and report every answer that changed",
		Run:     runReplay,
	})
}

func runReplay(env *Env) error {
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	var tf targetFlags
	fs.StringVar(&tf.config, "config", "", "read profiles from this file instead of the nearest lspdev.toml")
	fs.StringVar(&tf.profile, "profile", "", "server profile from lspdev.toml")
	fs.StringVar(&tf.tcp, "tcp", "", "connect to host:port instead of stdio")
	fs.BoolVar(&tf.listen, "listen", false, "listen and let the server connect to {port}")
	root := fs.String("root", "", "send this directory as the workspace root in place of the recorded one")
	timeout := fs.Duration("request-timeout", replay.DefaultRequestTimeout, "how long each request may take")
	var ignore stringList
	fs.Var(&ignore, "ignore", "a JSON path left out of both answers before comparing, such as $.items[*].sortText (repeatable)")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "replay [flags] RECORDING [-- server argv...]")
	}
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errclass.Usage{Msg: "replay takes one recording file"}
	}
	rec, err := readRecording(pos[0])
	if err != nil {
		return err
	}
	// With no server named, start the one the recording names.
	if len(argv) == 0 && tf.profile == "" && tf.config == "" && tf.tcp == "" {
		argv = rec.Header.Server
	}
	t, _, err := tf.target(argv)
	if err != nil {
		return err
	}
	opts := replay.Options{Ignore: ignore, RequestTimeout: *timeout}
	if *root != "" {
		opts.Root = session.FileURI(*root)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	link, err := t.Link(ctx)
	if err != nil {
		return err
	}
	r, err := replay.Run(ctx, link, rec, opts)
	switch {
	case err != nil:
		err = errclass.Incomplete{Err: fmt.Errorf("the replay stopped: %w", err)}
	case len(r.Differences) > 0:
		err = errclass.Assertion{Err: fmt.Errorf("%d answers differ from the recording", len(r.Differences))}
	}
	if env.Global.Format == FormatJSON {
		var werr error
		if err == nil {
			werr = render.SuccessJSON(env.Stdout, "replay", r)
		} else {
			werr = render.FailureResultJSON(env.Stdout, "replay", err, r)
			err = errclass.Rendered{Err: err}
		}
		if werr != nil {
			return errclass.Internal{Err: werr}
		}
		return err
	}
	if werr := humanReplay(env.Stdout, r); werr != nil {
		return errclass.Internal{Err: werr}
	}
	return err
}

func humanReplay(w io.Writer, r *replay.Report) error {
	if r == nil {
		return nil
	}
	if _, err := fmt.Fprintf(w, "sent %d messages, compared %d answers: %d differences\n", r.Sent, r.Compared, len(r.Differences)); err != nil {
		return err
	}
	for _, d := range r.Differences {
		recorded, live := string(d.Recorded), string(d.Live)
		if recorded == "" {
			recorded = "(absent)"
		}
		if live == "" {
			live = "(absent)"
		}
		path := d.Path
		if path == "" {
			path = "/"
		}
		if _, err := fmt.Fprintf(w, "  message %d %s %s: recorded %s, live %s\n", d.Seq, d.Method, path, recorded, live); err != nil {
			return err
		}
	}
	for _, s := range r.Skipped {
		if _, err := fmt.Fprintf(w, "  skipped %s\n", s); err != nil {
			return err
		}
	}
	return nil
}
