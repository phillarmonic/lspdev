package cli

import (
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/render"
	"github.com/phillarmonic/lspdev/internal/version"
)

func init() {
	Register(Command{
		Name:    "version",
		Summary: "Print the lspdev build identity",
		Run:     runVersion,
	})
}

func runVersion(env *Env) error {
	if len(env.Args) > 0 {
		return errclass.Usage{Msg: "version takes no arguments"}
	}
	info := version.Current()
	write := render.VersionHuman
	if env.Global.Format == FormatJSON {
		write = render.VersionJSON
	}
	if err := write(env.Stdout, info); err != nil {
		return errclass.Internal{Err: err}
	}
	return nil
}
