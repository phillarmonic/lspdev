// Package runner runs a loaded scenario suite: every case once per cell
// of its client profile by LSP version matrix, each on a fresh server
// session and a fresh copy of the workspace, with the conformance engine
// observing every message.
package runner

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/phillarmonic/lspdev/internal/assert"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Status is how a case or step ended.
type Status string

// The statuses. A failed case broke an assertion or a conformance rule;
// an errored one could not run to the end, such as a server that would
// not start.
const (
	Passed  Status = "passed"
	Failed  Status = "failed"
	Errored Status = "error"
	Skipped Status = "skipped"
)

// Counts tallies case outcomes.
type Counts struct {
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Errored int `json:"errored"`
	Skipped int `json:"skipped"`
}

func (c *Counts) add(s Status) {
	switch s {
	case Passed:
		c.Passed++
	case Failed:
		c.Failed++
	case Errored:
		c.Errored++
	case Skipped:
		c.Skipped++
	}
}

// Total is the number of cases counted.
func (c Counts) Total() int { return c.Passed + c.Failed + c.Errored + c.Skipped }

// Suite is one suite's run.
type Suite struct {
	Name   string  `json:"name"`
	File   string  `json:"file"`
	Cases  []*Case `json:"cases"`
	Counts Counts  `json:"counts"`
}

// Case is one case in one matrix cell.
type Case struct {
	// err carries the exit class of an errored case, or of a failure.
	err      error
	Name     string `json:"name"`
	Client   string `json:"clientProfile"`
	Spec     string `json:"spec"`
	Status   Status `json:"status"`
	Encoding string `json:"positionEncoding,omitzero"`
	// Reason says in one line why the case did not pass, or why it was
	// skipped.
	Reason string  `json:"reason,omitzero"`
	Steps  []*Step `json:"steps"`
	// Violations are the conformance violations at or above fail_on:
	// the ones that failed the case.
	Violations []engine.Violation `json:"violations"`
	// Conformance counts every violation the case's session recorded.
	Conformance engine.Counts `json:"conformance"`
	Suppressed  int           `json:"suppressed,omitzero"`
	Duration    Millis        `json:"durationMs"`
}

// Step is one step's outcome.
type Step struct {
	Op         string          `json:"op"`
	ID         string          `json:"id,omitzero"`
	Status     Status          `json:"status"`
	Error      string          `json:"error,omitzero"`
	Assertions []assert.Result `json:"assertions"`
	Index      int             `json:"index"`
	Duration   Millis          `json:"durationMs"`
}

// Millis is a duration that JSON carries as fractional milliseconds.
type Millis time.Duration

// MarshalJSON writes the duration in milliseconds.
func (m Millis) MarshalJSON() ([]byte, error) {
	return json.Marshal(float64(time.Duration(m).Microseconds()) / 1000)
}

// Result is a run of one or more suites.
type Result struct {
	Suites []*Suite `json:"suites"`
	Counts Counts   `json:"counts"`
}

// Add appends a suite's run and its counts.
func (r *Result) Add(s *Suite) {
	r.Suites = append(r.Suites, s)
	r.Counts.Passed += s.Counts.Passed
	r.Counts.Failed += s.Counts.Failed
	r.Counts.Errored += s.Counts.Errored
	r.Counts.Skipped += s.Counts.Skipped
}

// Err is the exit class the run earned, worst first: an internal error,
// then a server that could not be reached, then a failed assertion, then
// a conformance or lifecycle failure, then a case that ran out of time.
func (r *Result) Err() error {
	var first [errclass.ExitInternal + 1]error
	n := map[int]int{}
	for _, s := range r.Suites {
		for _, c := range s.Cases {
			if c.err == nil {
				continue
			}
			code := errclass.ExitCode(c.err)
			n[code]++
			if first[code] == nil {
				first[code] = fmt.Errorf("%s [%s@%s]: %w", c.Name, c.Client, c.Spec, c.err)
			}
		}
	}
	for _, code := range []int{errclass.ExitInternal, errclass.ExitConnection, errclass.ExitAssertion, errclass.ExitProtocol, errclass.ExitIncomplete, errclass.ExitUsage} {
		err := first[code]
		if err == nil {
			continue
		}
		if n[code] > 1 {
			err = fmt.Errorf("%w (and %d more)", err, n[code]-1)
		}
		return classed(code, err)
	}
	return nil
}

// classed wraps err in the class code names, unless it already has it.
func classed(code int, err error) error {
	if c, ok := errors.AsType[errclass.Classed](err); ok && c.ExitClass() == code {
		return errorString{err}
	}
	switch code {
	case errclass.ExitConnection:
		return errclass.Connection{Err: err}
	case errclass.ExitAssertion:
		return errclass.Assertion{Err: err}
	case errclass.ExitProtocol:
		return errclass.Protocol{Err: err}
	case errclass.ExitIncomplete:
		return errclass.Incomplete{Err: err}
	case errclass.ExitUsage:
		return errclass.Usage{Err: err}
	}
	return errclass.Internal{Err: err}
}

// errorString keeps the wrapped error's class while its message carries
// the case name.
type errorString struct{ err error }

func (e errorString) Error() string { return e.err.Error() }
func (e errorString) Unwrap() error { return e.err }
