package process

import (
	"strings"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Error is a process failure with the child's stderr tail attached. It is
// always wrapped in errclass.Connection, so it exits 10.
type Error struct {
	Err    error
	Op     string
	Stderr string
}

func (e *Error) Error() string {
	msg := "process " + e.Op + ": " + e.Err.Error()
	if tail := strings.TrimSpace(e.Stderr); tail != "" {
		msg += "\nserver stderr:\n" + tail
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

func connErr(op string, err error, stderr string) error {
	return errclass.Connection{Err: &Error{Op: op, Err: err, Stderr: stderr}}
}
