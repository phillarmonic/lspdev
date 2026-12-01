// Package errclass maps lspdev failures to stable process exit codes. The
// codes match mcpdev, plus 50 for performance budgets, which only lspdev has.
package errclass

import "errors"

// Exit codes. Scripts branch on these, so they never change meaning.
const (
	ExitOK              = 0
	ExitUsage           = 2
	ExitConnection      = 10
	ExitProtocol        = 20
	ExitAssertion       = 30
	ExitInterfaceChange = 40
	ExitBudget          = 50
	ExitIncomplete      = 60
	ExitInternal        = 70
)

// Classed is implemented by every error that carries an exit class.
type Classed interface {
	error
	ExitClass() int
}

// ExitCode returns the exit class of err: 0 for nil, the class of the first
// classed error in the chain, and 70 for anything unclassified.
func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	if c, ok := errors.AsType[Classed](err); ok {
		return c.ExitClass()
	}
	return ExitInternal
}

// Category returns the machine-readable name of err's class, or "" for nil.
func Category(err error) string {
	if err == nil {
		return ""
	}
	return CategoryOf(ExitCode(err))
}

// CategoryOf names an exit code.
func CategoryOf(code int) string {
	switch code {
	case ExitOK:
		return "ok"
	case ExitUsage:
		return "usage"
	case ExitConnection:
		return "connection"
	case ExitProtocol:
		return "protocol"
	case ExitAssertion:
		return "assertion"
	case ExitInterfaceChange:
		return "interface_change"
	case ExitBudget:
		return "budget"
	case ExitIncomplete:
		return "incomplete"
	}
	return "internal"
}

// Rendered marks an error whose command already wrote its own result
// envelope, so the CLI only reports the message on stderr and exits.
type Rendered struct{ Err error }

func (e Rendered) Error() string {
	if e.Err == nil {
		return "command failed"
	}
	return e.Err.Error()
}

func (e Rendered) Unwrap() error { return e.Err }

// IsRendered reports whether err is marked as already rendered.
func IsRendered(err error) bool {
	_, ok := errors.AsType[Rendered](err)
	return ok
}
