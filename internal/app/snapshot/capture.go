// Package snapshot captures a running server's interface: it starts the
// server, waits for it to settle, records what it advertises, and shuts
// it down cleanly.
package snapshot

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/metamodel/data"
	snap "github.com/phillarmonic/lspdev/internal/snapshot"
)

// Defaults for settling.
const (
	// DefaultQuiet is how long the server must send nothing before its
	// registrations count as settled.
	DefaultQuiet = 300 * time.Millisecond
	// DefaultSettle bounds the wait. A server still talking then gives an
	// incomplete snapshot.
	DefaultSettle = 5 * time.Second
)

// Settle says how long to wait for a server to go quiet.
type Settle struct {
	Quiet, Timeout time.Duration
}

// Capture snapshots the server t names.
func Capture(ctx context.Context, t session.Target, st Settle) (*snap.Snapshot, error) {
	if st.Quiet <= 0 {
		st.Quiet = DefaultQuiet
	}
	if st.Timeout <= 0 {
		st.Timeout = DefaultSettle
	}
	if t.Spec == "" {
		t.Spec = data.DefaultVersion
	}
	if t.Client == "" {
		t.Client = clientprofile.Default
	}
	var last atomic.Int64
	last.Store(time.Now().UnixNano())
	cfg := client.Config{Tap: func(e jsonrpc.Event) {
		if e.Direction == jsonrpc.Inbound {
			last.Store(time.Now().UnixNano())
		}
	}}
	s, err := session.Open(ctx, t, cfg)
	if err != nil {
		return nil, err
	}
	settled, err := waitQuiet(ctx, &last, st)
	if err != nil {
		s.Abort(ctx)
		return nil, session.Classify(err, nil)
	}
	var reasons []string
	if !settled {
		reasons = append(reasons, snap.ReasonUnsettled)
	}
	out, err := snap.FromClient(s.Client, t.Spec, t.Client, reasons...)
	if err != nil {
		s.Abort(ctx)
		return nil, err
	}
	_, err = s.Close(ctx)
	return out, err
}

// waitQuiet waits until no message arrived for st.Quiet, and reports
// false when st.Timeout passed first.
func waitQuiet(ctx context.Context, last *atomic.Int64, st Settle) (bool, error) {
	deadline := time.Now().Add(st.Timeout)
	for {
		idle := time.Since(time.Unix(0, last.Load()))
		if idle >= st.Quiet {
			return true, nil
		}
		wait := st.Quiet - idle
		if left := time.Until(deadline); left <= 0 {
			return false, nil
		} else if wait > left {
			wait = left
		}
		t := time.NewTimer(wait)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return false, ctx.Err()
		}
	}
}
