package cli

import (
	"errors"
	"flag"
	"io"

	"github.com/phillarmonic/lspdev/internal/app/rules"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all" // register every rule family
	"github.com/phillarmonic/lspdev/internal/errclass"
)

func init() {
	Register(Command{
		Name:    "rules",
		Summary: "List conformance rules",
		Run:     runRules,
	})
}

func runRules(env *Env) error {
	fs := flag.NewFlagSet("rules", flag.ContinueOnError)
	version := fs.String("spec", "3.17", "LSP version whose rules to list: 3.17, 3.18, or all")
	pos, argv, err := parseArgs(fs, env.Args)
	if errors.Is(err, flag.ErrHelp) {
		return usage(env.Stdout, fs, "rules [--spec 3.17|3.18|all]")
	}
	if err != nil {
		return err
	}
	if len(pos) > 0 || argv != nil {
		return errclass.Usage{Msg: "rules takes no arguments"}
	}
	l, err := rules.List(engine.Default, *version)
	if err != nil {
		return err
	}
	return emit(env, "rules", l, func(w io.Writer) error { return rules.Human(w, l) }, nil)
}
