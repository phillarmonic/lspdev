package cli

import (
	"io"

	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/render"
)

// exit turns a command's returned error into its exit class. On failure the
// message goes to stderr; in JSON mode a failure envelope also goes to
// stdout, unless the command already rendered its own result document.
func exit(stdout, stderr io.Writer, format Format, command string, err error) int {
	if err == nil {
		return errclass.ExitOK
	}
	if format == FormatJSON && !errclass.IsRendered(err) {
		if werr := render.FailureJSON(stdout, command, err); werr != nil {
			_ = render.Diagnostic(stderr, werr)
			return errclass.ExitInternal
		}
	}
	_ = render.Diagnostic(stderr, err)
	return errclass.ExitCode(err)
}
