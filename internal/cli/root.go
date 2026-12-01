package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Run parses argv (including the program name), executes one command, and
// returns its exit class.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		args = args[1:]
	}
	g, name, rest, err := parseGlobal(args)
	if err != nil {
		return exit(stdout, stderr, g.Format, name, err)
	}
	if name == "" {
		if g.Help {
			writeHelp(stdout)
			return errclass.ExitOK
		}
		writeHelp(stderr)
		return errclass.ExitUsage
	}
	cmd, ok := lookup(name)
	if !ok {
		return exit(stdout, stderr, g.Format, name, errclass.Usage{Msg: "unknown command " + name})
	}
	return exit(stdout, stderr, g.Format, name, cmd.Run(&Env{Global: g, Args: rest, Stdout: stdout, Stderr: stderr}))
}

func writeHelp(w io.Writer) {
	var b strings.Builder
	b.WriteString("lspdev drives a Language Server Protocol server and checks it against the spec.\n\n")
	b.WriteString("Usage:\n  lspdev [--format human|json] <command> [args]\n\nCommands:\n")
	for _, c := range commands() {
		fmt.Fprintf(&b, "  %-12s %s\n", c.Name, c.Summary)
	}
	_, _ = io.WriteString(w, b.String())
}
