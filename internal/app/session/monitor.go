package session

import (
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/process"
)

// Monitor watches every session opened from a Target, whichever command
// opens it, so lspdev bench can measure a suite or a check run without
// either knowing. A Monitor is called from several sessions at once.
type Monitor interface {
	// Begin is called as a session starts. It returns a tap that sees
	// every frame of the session and a function called once when the
	// session has ended, with its timing and the server process, which
	// is nil when lspdev did not start one. A session that failed to
	// start ends with whatever timing it reached.
	Begin() (tap jsonrpc.Tap, end func(Timing, *process.Proc))
}

// both chains two taps, either of which may be nil.
func both(a, b jsonrpc.Tap) jsonrpc.Tap {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	return func(ev jsonrpc.Event) {
		a(ev)
		b(ev)
	}
}

// finish tells the monitor, once, that the session has ended.
func (s *Session) finish() {
	if s.end == nil {
		return
	}
	end := s.end
	s.end = nil
	var proc *process.Proc
	if s.Client != nil {
		proc = s.Client.Link().Process()
	}
	end(s.Timing, proc)
}
