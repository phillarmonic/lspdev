package diagstore

import (
	"context"
	"fmt"
	"time"
)

// DefaultQuiet is the quiet period Settle uses when none is given.
const DefaultQuiet = 250 * time.Millisecond

// SettleOptions says what "settled" means for one wait.
type SettleOptions struct {
	// Version, with URI, waits for diagnostics that name this version.
	// Diagnostics published without a version satisfy it.
	Version *int32
	// URI waits until the store holds diagnostics for this document.
	URI string
	// Quiet is how long nothing may change before diagnostics count as
	// settled. Zero means DefaultQuiet.
	Quiet time.Duration
	// IgnoreProgress settles even while work-done progress is running.
	IgnoreProgress bool
}

// NotSettledError is returned when the context ends before diagnostics
// settle. It says which condition was still unmet.
type NotSettledError struct {
	Err    error
	Reason string
}

func (e *NotSettledError) Error() string {
	return fmt.Sprintf("diagnostics did not settle: %s: %v", e.Reason, e.Err)
}

func (e *NotSettledError) Unwrap() error { return e.Err }

// Settle waits until diagnostics have settled: every condition in opts
// holds and nothing has changed for the quiet period. A publish, a full
// pull, or progress starting or ending restarts the quiet period. It
// returns the entry for opts.URI, or a zero Entry when no URI was given.
//
// Settle reads time only through the time package, so a test in a
// testing/synctest bubble decides it without waiting on a real clock.
func (s *Store) Settle(ctx context.Context, opts SettleOptions) (Entry, error) {
	quiet := opts.Quiet
	if quiet <= 0 {
		quiet = DefaultQuiet
	}
	for {
		s.mu.Lock()
		reason := s.unmetLocked(opts)
		wait := quiet - time.Since(s.lastChange)
		changed := s.changed
		var entry Entry
		if e, ok := s.entries[opts.URI]; ok {
			entry = clone(e)
		}
		s.mu.Unlock()
		if reason == "" && wait <= 0 {
			return entry, nil
		}
		if err := wake(ctx, changed, reason, wait); err != nil {
			return entry, err
		}
	}
}

// wake blocks until the store changes, the quiet period runs out (only
// when every other condition holds), or ctx ends.
func wake(ctx context.Context, changed <-chan struct{}, reason string, wait time.Duration) error {
	var timer <-chan time.Time
	if reason == "" {
		reason = "changes within the quiet period"
		t := time.NewTimer(wait)
		defer t.Stop()
		timer = t.C
	}
	select {
	case <-changed:
	case <-timer:
	case <-ctx.Done():
		return &NotSettledError{Reason: reason, Err: ctx.Err()}
	}
	return nil
}

// unmetLocked names the first condition other than quiet that does not
// hold, or returns "".
func (s *Store) unmetLocked(opts SettleOptions) string {
	if !opts.IgnoreProgress && len(s.work) > 0 {
		return fmt.Sprintf("%d work-done progress still running", len(s.work))
	}
	if opts.URI == "" {
		return ""
	}
	e, ok := s.entries[opts.URI]
	if !ok {
		return "no diagnostics yet for " + opts.URI
	}
	// The version on a publish is optional, so a server that omits it
	// cannot name the one it answered; only a named mismatch keeps waiting.
	if opts.Version != nil && e.Version != nil && *e.Version != *opts.Version {
		return fmt.Sprintf("diagnostics for %s have version %d, want version %d", opts.URI, *e.Version, *opts.Version)
	}
	return ""
}
