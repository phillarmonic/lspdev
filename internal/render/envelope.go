package render

import (
	json "encoding/json/v2"
	"fmt"
	"io"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

//nolint:govet // JSON key order follows the CLI contract envelope
type successEnvelope struct {
	OK      bool   `json:"ok"`
	Command string `json:"command"`
	Result  any    `json:"result"`
}

//nolint:govet // JSON key order follows the CLI contract envelope
type failureEnvelope struct {
	OK       bool   `json:"ok"`
	Command  string `json:"command"`
	Error    string `json:"error"`
	Class    string `json:"class"`
	ExitCode int    `json:"exit_code"`
}

// SuccessJSON writes {"ok":true,"command":...,"result":...}.
func SuccessJSON(w io.Writer, command string, result any) error {
	return writeJSON(w, successEnvelope{OK: true, Command: command, Result: result})
}

// FailureJSON writes the failure envelope for err. The error message matches
// mcpdev's string field; class and exit_code name the exit class.
func FailureJSON(w io.Writer, command string, err error) error {
	env := failureEnvelope{Command: command, Class: "internal", ExitCode: errclass.ExitInternal, Error: "unknown error"}
	if err != nil {
		env.Error = err.Error()
		env.Class = errclass.Category(err)
		env.ExitCode = errclass.ExitCode(err)
	}
	return writeJSON(w, env)
}

//nolint:govet // JSON key order follows the CLI contract envelope
type failureResultEnvelope struct {
	OK       bool   `json:"ok"`
	Command  string `json:"command"`
	Error    string `json:"error"`
	Class    string `json:"class"`
	ExitCode int    `json:"exit_code"`
	Result   any    `json:"result"`
}

// FailureResultJSON writes the failure envelope for err with the
// command's result alongside, for a command such as check whose result
// explains the failure.
func FailureResultJSON(w io.Writer, command string, err error, result any) error {
	return writeJSON(w, failureResultEnvelope{
		Command: command, Error: err.Error(), Class: errclass.Category(err), ExitCode: errclass.ExitCode(err), Result: result,
	})
}

// Diagnostic writes one "lspdev: <message>" line, for stderr.
func Diagnostic(w io.Writer, err error) error {
	_, werr := fmt.Fprintf(w, "lspdev: %v\n", err)
	return werr
}

func writeJSON(w io.Writer, v any) error {
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}
