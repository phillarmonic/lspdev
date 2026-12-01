package cli

import (
	"errors"
	"flag"
	"fmt"

	appsnap "github.com/phillarmonic/lspdev/internal/app/snapshot"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/snapshot"
)

func init() {
	Register(Command{
		Name:    "snapshot",
		Summary: "Write a deterministic snapshot of a server's advertised interface",
		Run:     runSnapshot,
	})
}

func runSnapshot(env *Env) error {
	fs := flag.NewFlagSet("snapshot", flag.ContinueOnError)
	var tf targetFlags
	tf.register(fs)
	out := fs.String("out", "", "write the snapshot to this file instead of stdout")
	st := settleFlags(fs)
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "snapshot [flags] [-- server argv...]")
	}
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return errclass.Usage{Msg: "snapshot takes no arguments; put the server command after --"}
	}
	t, timeout, err := tf.target(argv)
	if err != nil {
		return err
	}
	ctx, cancel := commandContext(timeout)
	defer cancel()
	s, err := appsnap.Capture(ctx, t, *st)
	if s == nil {
		return err
	}
	var incomplete error
	if s.Incomplete {
		incomplete = errclass.Incomplete{Err: fmt.Errorf("the server was still sending messages after %s, so registrations may be missing", st.Timeout)}
	}
	if *out == "" {
		b, eerr := snapshot.Encode(s)
		if eerr != nil {
			return errclass.Internal{Err: eerr}
		}
		if _, werr := env.Stdout.Write(b); werr != nil {
			return errclass.Internal{Err: werr}
		}
		return errors.Join(err, incomplete)
	}
	// An incomplete capture never replaces a baseline that exists.
	if incomplete != nil && fileExists(*out) {
		return fmt.Errorf("%s left as it was: %w", *out, incomplete)
	}
	if werr := snapshot.WriteFile(*out, s); werr != nil {
		return errclass.Internal{Err: werr}
	}
	_, _ = fmt.Fprintf(env.Stderr, "lspdev: wrote %s\n", *out)
	return errors.Join(err, incomplete)
}

// settleFlags registers how long a capture waits for a server to settle.
func settleFlags(fs *flag.FlagSet) *appsnap.Settle {
	var st appsnap.Settle
	fs.DurationVar(&st.Quiet, "quiet", appsnap.DefaultQuiet, "the server must send nothing this long before its registrations count as settled")
	fs.DurationVar(&st.Timeout, "settle-timeout", appsnap.DefaultSettle, "give up waiting for the server to settle after this long, and mark the snapshot incomplete")
	return &st
}
