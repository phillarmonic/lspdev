package errclass

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestExitCodeAndCategory(t *testing.T) {
	cause := errors.New("cause")
	cases := []struct {
		err      error
		category string
		code     int
	}{
		{nil, "", ExitOK},
		{Usage{Msg: "bad flag"}, "usage", ExitUsage},
		{Connection{Err: cause}, "connection", ExitConnection},
		{Protocol{Err: cause}, "protocol", ExitProtocol},
		{Assertion{Err: cause}, "assertion", ExitAssertion},
		{InterfaceChange{Err: cause}, "interface_change", ExitInterfaceChange},
		{Budget{Err: cause}, "budget", ExitBudget},
		{Incomplete{Err: cause}, "incomplete", ExitIncomplete},
		{Internal{Err: cause}, "internal", ExitInternal},
		{errors.New("mystery"), "internal", ExitInternal},
		{fmt.Errorf("wrapped: %w", Budget{}), "budget", ExitBudget},
		{Rendered{Err: Assertion{}}, "assertion", ExitAssertion},
	}
	for _, c := range cases {
		if got := ExitCode(c.err); got != c.code {
			t.Errorf("%v: code %d, want %d", c.err, got, c.code)
		}
		if got := Category(c.err); got != c.category {
			t.Errorf("%v: category %q, want %q", c.err, got, c.category)
		}
	}
}

func TestUnwrapAndMessages(t *testing.T) {
	if !errors.Is(Connection{Err: context.Canceled}, context.Canceled) {
		t.Fatal("unwrap")
	}
	if got := (Usage{Msg: "bad", Err: errors.New("x")}).Error(); got != "bad: x" {
		t.Fatal(got)
	}
	for _, e := range []error{Usage{}, Connection{}, Protocol{}, Assertion{}, InterfaceChange{}, Budget{}, Incomplete{}, Internal{}, Rendered{}} {
		if e.Error() == "" {
			t.Errorf("%T: empty message", e)
		}
	}
}

func TestIsRendered(t *testing.T) {
	if IsRendered(Assertion{}) || !IsRendered(fmt.Errorf("x: %w", Rendered{Err: Assertion{}})) {
		t.Fatal("IsRendered")
	}
}
