package cli

import (
	"strings"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Format selects how a command writes its result to stdout.
type Format string

// Output formats accepted by --format.
const (
	FormatHuman Format = "human"
	FormatJSON  Format = "json"
)

// Global holds the options accepted before the command name.
type Global struct {
	Format Format
	Help   bool
}

// parseGlobal consumes global flags up to the command name and returns the
// command name plus its remaining arguments.
func parseGlobal(args []string) (Global, string, []string, error) {
	g := Global{Format: FormatHuman}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			g.Help = true
		case a == "-o" || a == "--format":
			if i+1 >= len(args) {
				return g, "", nil, errclass.Usage{Msg: a + " needs a value"}
			}
			i++
			f, err := parseFormat(args[i])
			if err != nil {
				return g, "", nil, err
			}
			g.Format = f
		case strings.HasPrefix(a, "--format="):
			f, err := parseFormat(strings.TrimPrefix(a, "--format="))
			if err != nil {
				return g, "", nil, err
			}
			g.Format = f
		case strings.HasPrefix(a, "-"):
			return g, "", nil, errclass.Usage{Msg: "unknown global flag " + a}
		default:
			return g, a, args[i+1:], nil
		}
	}
	return g, "", nil, nil
}

func parseFormat(v string) (Format, error) {
	switch Format(v) {
	case FormatHuman, FormatJSON:
		return Format(v), nil
	}
	return "", errclass.Usage{Msg: "unknown --format " + v}
}
