package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/config"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/render"
)

// DefaultTimeout bounds a command that talks to a server when neither a
// flag nor the profile sets one.
const DefaultTimeout = 30 * time.Second

// targetFlags are the flags every server command takes to choose the
// server and how to talk to it.
type targetFlags struct {
	// budgets are the profile's [profiles.NAME.budgets], once fromConfig
	// has read it.
	budgets                                            map[string]string
	config, profile, spec, client, root, tcp, settings string
	// specs and clients replace spec and client for a matrix command.
	specs, clients stringList
	timeout        time.Duration
	listen         bool
	// matrix makes --spec and --client repeatable.
	matrix bool
}

func (tf *targetFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&tf.config, "config", "", "read profiles from this file instead of the nearest lspdev.toml")
	fs.StringVar(&tf.profile, "profile", "", "server profile from lspdev.toml")
	if tf.matrix {
		fs.Var(&tf.specs, "spec", "LSP version: 3.17 (default), 3.18, or all (repeatable)")
		fs.Var(&tf.clients, "client", "client capability profile, or all (repeatable): "+strings.Join(clientprofile.Names(), ", "))
		fs.Var(&tf.clients, "client-profile", "the same as --client")
	} else {
		fs.StringVar(&tf.spec, "spec", "", "LSP version: 3.17 (default) or 3.18")
		fs.StringVar(&tf.client, "client", "", "client capability profile: "+strings.Join(clientprofile.Names(), ", "))
	}
	fs.StringVar(&tf.root, "root", "", "workspace root directory")
	fs.StringVar(&tf.tcp, "tcp", "", "connect to host:port instead of stdio")
	fs.BoolVar(&tf.listen, "listen", false, "listen and let the server connect to {port}")
	fs.StringVar(&tf.settings, "settings", "", "JSON answering workspace/configuration")
	fs.DurationVar(&tf.timeout, "timeout", 0, "bound the whole command (default 30s)")
}

// target builds the session target from the server argv after --, or
// from a profile in lspdev.toml, with flags taking precedence.
func (tf *targetFlags) target(argv []string) (session.Target, time.Duration, error) {
	var t session.Target
	timeout := DefaultTimeout
	if len(argv) > 0 {
		if tf.profile != "" {
			return t, 0, errclass.Usage{Msg: "give a server command after -- or --profile, not both"}
		}
		t.Argv = argv
	} else if err := tf.fromConfig(&t, &timeout); err != nil {
		return t, 0, err
	}
	if tf.spec != "" {
		t.Spec = tf.spec
	}
	if tf.client != "" {
		t.Client = tf.client
	}
	if tf.root != "" {
		t.Root = tf.root
	}
	if tf.settings != "" {
		v, err := config.JSON(tf.settings, "")
		if err != nil || !v.IsValid() {
			return t, 0, errclass.Usage{Msg: "--settings is not valid JSON"}
		}
		t.Settings = v
	}
	switch {
	case tf.tcp != "" && tf.listen:
		return t, 0, errclass.Usage{Msg: "use --tcp or --listen, not both"}
	case tf.tcp != "":
		t.Transport, t.Address = config.TransportTCP, tf.tcp
	case tf.listen:
		t.Transport = config.TransportListen
	}
	if t.Spec == "" {
		t.Spec = "3.17"
	}
	if t.Client == "" {
		t.Client = clientprofile.Default
	}
	if !slices.Contains([]string{"3.17", "3.18"}, t.Spec) {
		return t, 0, errclass.Usage{Msg: "--spec must be 3.17 or 3.18"}
	}
	if !slices.Contains(clientprofile.Names(), t.Client) {
		return t, 0, errclass.Usage{Msg: fmt.Sprintf("unknown --client %q; profiles: %s", t.Client, strings.Join(clientprofile.Names(), ", "))}
	}
	if tf.timeout > 0 {
		timeout = tf.timeout
	}
	return t, timeout, nil
}

// cells expands the matrix flags into cells, defaulting to the target's
// own spec and client, which come from the profile or the defaults.
func (tf *targetFlags) cells(t session.Target) ([]clientprofile.Cell, error) {
	clients, specs := []string(tf.clients), []string(tf.specs)
	if len(clients) == 0 {
		clients = []string{t.Client}
	}
	if len(specs) == 0 {
		specs = []string{t.Spec}
	}
	cells, err := clientprofile.Matrix(clients, specs)
	if err != nil {
		return nil, errclass.Usage{Msg: err.Error()}
	}
	return cells, nil
}

func (tf *targetFlags) fromConfig(t *session.Target, timeout *time.Duration) error {
	path := tf.config
	if path == "" {
		wd, err := os.Getwd()
		if err != nil {
			return errclass.Internal{Err: err}
		}
		if path = config.Find(wd); path == "" {
			return errclass.Usage{Msg: "no server: give its command after --, or add a profile to lspdev.toml"}
		}
	}
	f, err := config.Load(path)
	if err != nil {
		return err
	}
	p, err := f.Profile(tf.profile)
	if err != nil {
		return err
	}
	p = f.Resolve(p)
	tf.budgets = p.Budgets
	*t = session.Target{
		Argv: p.Command, Dir: p.Cwd, Env: p.Env, Transport: p.Transport, Address: p.Address,
		Spec: p.Spec, Client: p.Client, Root: p.Root,
	}
	if t.Settings, err = config.JSON(p.Settings, p.SettingsFile); err != nil {
		return err
	}
	if t.InitOptions, err = config.JSON(p.InitOptions, p.InitOptionsFile); err != nil {
		return err
	}
	if p.Timeout != "" {
		*timeout, _ = time.ParseDuration(p.Timeout) // validated on load
	}
	return nil
}

// parseArgs parses flags that may sit between positional arguments, and
// splits off the server argv after --.
func parseArgs(fs *flag.FlagSet, args []string) (positional, serverArgv []string, err error) {
	if i := slices.Index(args, "--"); i >= 0 {
		args, serverArgv = args[:i], args[i+1:]
	}
	fs.SetOutput(io.Discard)
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, nil, err
			}
			return nil, nil, errclass.Usage{Err: err, Msg: fs.Name()}
		}
		if fs.NArg() == 0 {
			return positional, serverArgv, nil
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// commandContext bounds a command by its timeout and by an interrupt.
func commandContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	return ctx, func() { cancel(); stop() }
}

// usage prints a command's synopsis and flags for --help.
func usage(w io.Writer, fs *flag.FlagSet, synopsis string) error {
	_, _ = fmt.Fprintf(w, "Usage:\n  lspdev %s\n\nFlags:\n", synopsis)
	fs.SetOutput(w)
	fs.PrintDefaults()
	return nil
}

// emit writes a command's result in the chosen format. err is the
// session's closing error: in JSON mode it replaces the success envelope,
// so stdout never carries two documents.
func emit(env *Env, command string, result any, human func(io.Writer) error, err error) error {
	if env.Global.Format == FormatJSON {
		if err != nil {
			return err
		}
		if werr := render.SuccessJSON(env.Stdout, command, result); werr != nil {
			return errclass.Internal{Err: werr}
		}
		return nil
	}
	if werr := human(env.Stdout); werr != nil {
		return errclass.Internal{Err: werr}
	}
	return err
}
