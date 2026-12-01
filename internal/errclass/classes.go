package errclass

// message returns err's text, or fallback when err is nil.
func message(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	return err.Error()
}

// Usage is bad argv or configuration (exit 2).
type Usage struct {
	Err error
	Msg string
}

func (e Usage) Error() string {
	switch {
	case e.Msg != "" && e.Err != nil:
		return e.Msg + ": " + e.Err.Error()
	case e.Msg != "":
		return e.Msg
	}
	return message(e.Err, "usage error")
}

func (e Usage) Unwrap() error  { return e.Err }
func (e Usage) ExitClass() int { return ExitUsage }

// Connection is a failure to spawn or reach the server (exit 10).
type Connection struct{ Err error }

func (e Connection) Error() string  { return message(e.Err, "connection error") }
func (e Connection) Unwrap() error  { return e.Err }
func (e Connection) ExitClass() int { return ExitConnection }

// Protocol is a base-protocol failure or an error-level conformance
// violation (exit 20).
type Protocol struct{ Err error }

func (e Protocol) Error() string  { return message(e.Err, "protocol error") }
func (e Protocol) Unwrap() error  { return e.Err }
func (e Protocol) ExitClass() int { return ExitProtocol }

// Assertion is a failed scenario expectation or fuzz invariant (exit 30).
type Assertion struct{ Err error }

func (e Assertion) Error() string  { return message(e.Err, "assertion failed") }
func (e Assertion) Unwrap() error  { return e.Err }
func (e Assertion) ExitClass() int { return ExitAssertion }

// InterfaceChange is a change in a server's public interface found by diff
// (exit 40).
type InterfaceChange struct{ Err error }

func (e InterfaceChange) Error() string  { return message(e.Err, "interface changed") }
func (e InterfaceChange) Unwrap() error  { return e.Err }
func (e InterfaceChange) ExitClass() int { return ExitInterfaceChange }

// Budget is an exceeded performance budget or a regression against a
// baseline (exit 50).
type Budget struct{ Err error }

func (e Budget) Error() string  { return message(e.Err, "performance budget exceeded") }
func (e Budget) Unwrap() error  { return e.Err }
func (e Budget) ExitClass() int { return ExitBudget }

// Incomplete is an indeterminate result (exit 60).
type Incomplete struct{ Err error }

func (e Incomplete) Error() string  { return message(e.Err, "incomplete result") }
func (e Incomplete) Unwrap() error  { return e.Err }
func (e Incomplete) ExitClass() int { return ExitIncomplete }

// Internal is a bug in lspdev (exit 70).
type Internal struct{ Err error }

func (e Internal) Error() string  { return message(e.Err, "internal error") }
func (e Internal) Unwrap() error  { return e.Err }
func (e Internal) ExitClass() int { return ExitInternal }
