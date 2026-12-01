package client

import (
	"fmt"
	"slices"
)

// State is where a session is in the LSP lifecycle.
type State uint8

// Lifecycle states, in the order a well-behaved session passes them.
const (
	// StateUninitialized: connected, initialize not yet sent.
	StateUninitialized State = iota
	// StateInitializing: initialize sent or answered, initialized not
	// yet sent.
	StateInitializing
	// StateInitialized: initialized sent; the session is in normal use.
	StateInitialized
	// StateShuttingDown: shutdown sent; only exit may follow.
	StateShuttingDown
	// StateExited: exit sent or the connection closed.
	StateExited
)

func (s State) String() string {
	switch s {
	case StateUninitialized:
		return "uninitialized"
	case StateInitializing:
		return "initializing"
	case StateInitialized:
		return "initialized"
	case StateShuttingDown:
		return "shuttingDown"
	case StateExited:
		return "exited"
	}
	return fmt.Sprintf("State(%d)", uint8(s))
}

// MarshalText makes State print as its name in JSON reports.
func (s State) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// StateError rejects a step the current state does not allow.
type StateError struct {
	// Op is the step that was attempted, such as "shutdown".
	Op    string
	State State
}

func (e *StateError) Error() string {
	return fmt.Sprintf("client: cannot %s while %s", e.Op, e.State)
}

// transitions lists, for each step, the states it may start from and the
// state it moves to.
var transitions = map[string]struct {
	from []State
	to   State
}{
	"initialize":  {from: []State{StateUninitialized}, to: StateInitializing},
	"initialized": {from: []State{StateInitializing}, to: StateInitialized},
	"shutdown":    {from: []State{StateInitialized}, to: StateShuttingDown},
	// The spec lets a client send exit at any point; a server that did not
	// see shutdown first exits with code 1.
	"exit": {from: []State{StateUninitialized, StateInitializing, StateInitialized, StateShuttingDown}, to: StateExited},
}

// advance moves the session through op, or reports why it cannot. The
// caller holds c.mu.
func (c *Client) advanceLocked(op string) error {
	t, ok := transitions[op]
	if !ok {
		return fmt.Errorf("client: unknown lifecycle step %q", op)
	}
	if !slices.Contains(t.from, c.state) {
		return &StateError{Op: op, State: c.state}
	}
	c.state = t.to
	return nil
}

func (c *Client) advance(op string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.advanceLocked(op)
}

// require reports a StateError unless the session is in one of states.
func (c *Client) require(op string, states ...State) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if slices.Contains(states, c.state) {
		return nil
	}
	return &StateError{Op: op, State: c.state}
}

// State reports the session's lifecycle state.
func (c *Client) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}
