package fuzz

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/diagstore"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// What a run can find.
const (
	// Crash: the server exited or closed the connection.
	Crash = "crash"
	// Hang: a request got no answer within the deadline.
	Hang = "hang"
	// Violation: the server broke a conformance rule at or above the
	// failing severity.
	Violation = "violation"
	// Unsettled: the server kept publishing diagnostics after the
	// session went quiet.
	Unsettled = "unsettled"
)

// outcome is what a run found and at which operation.
type outcome struct {
	kind   string
	detail string
	rule   string
	op     int
}

// runResult is one run of a session.
type runResult struct {
	found *outcome
	// codes holds the error code each request operation was answered
	// with, when it was an error.
	codes     map[int]int64
	encoding  string
	supported []string
	executed  int
}

// execute runs ops on a fresh server. The error is set only when the
// server cannot be started at all.
func (f *fuzzer) execute(ctx context.Context, ops []Op) (*runResult, error) {
	eng, err := engine.New(engine.Options{Version: f.target.Spec, Allow: f.opts.Allow})
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "lspdev-fuzz-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	t := f.target
	t.Root = dir
	stderr := &tail{}
	t.StderrTee = stderr
	s, err := session.Open(ctx, t, client.Config{Tap: eng.Tap()})
	if err != nil {
		return nil, err
	}
	r := &run{f: f, s: s, eng: eng, stderr: stderr, res: &runResult{codes: map[int]int64{}, encoding: string(s.Client.Encoding())}}
	supports := r.supports()
	p := newPlanner(session.FileURI(dir), f.lang, s.Client.Encoding(), supports)
	for i, op := range ops {
		for _, m := range p.plan(i, op) {
			r.send(ctx, m)
		}
		r.res.executed = i + 1
		if r.check(i); r.res.found != nil {
			s.Abort(ctx)
			return r.res, nil
		}
	}
	r.finish(ctx, len(ops)-1)
	return r.res, nil
}

// run is one session's state.
type run struct {
	f      *fuzzer
	s      *session.Session
	eng    *engine.Engine
	stderr *tail
	res    *runResult
	seen   int
	mu     sync.Mutex
}

func (r *run) supports() func(string) bool {
	var init struct {
		Capabilities map[string]jsontext.Value `json:"capabilities"`
	}
	_ = json.Unmarshal(r.s.Client.RawInitializeResult(), &init)
	for _, m := range Methods {
		if v, ok := init.Capabilities[capability[m]]; ok && string(v) != "false" && string(v) != "null" {
			r.res.supported = append(r.res.supported, m)
		}
	}
	return func(m string) bool { return slices.Contains(r.res.supported, m) }
}

func (r *run) found(o outcome) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.res.found == nil {
		r.res.found = &o
	}
}

func (r *run) send(ctx context.Context, m message) {
	c := r.s.Client
	switch {
	case m.notify:
		if err := c.Conn().Notify(ctx, m.method, m.params); err != nil {
			r.found(outcome{kind: Crash, detail: r.crashDetail(err), op: m.op})
		}
	case m.storm:
		var wg sync.WaitGroup
		for k := range m.count {
			wg.Go(func() { r.request(ctx, m, k%2 == 1) })
		}
		wg.Wait()
	default:
		r.request(ctx, m, m.cancel)
	}
}

// request sends one request and waits for it, or cancels it at once.
func (r *run) request(ctx context.Context, m message, cancel bool) {
	rctx, stop := context.WithTimeout(ctx, r.f.opts.Deadline)
	defer stop()
	if cancel {
		stop()
	}
	_, err := r.s.Client.Conn().Call(rctx, m.method, m.params)
	re, answered := errors.AsType[*jsonrpc.ResponseError](err)
	switch {
	case err == nil || cancel && errors.Is(err, context.Canceled):
	case answered:
		r.mu.Lock()
		if _, ok := r.res.codes[m.op]; !ok {
			r.res.codes[m.op] = re.Code
		}
		r.mu.Unlock()
	case errors.Is(err, context.DeadlineExceeded) && !r.dead():
		r.found(outcome{kind: Hang, detail: fmt.Sprintf("%s got no answer within %s", m.method, r.f.opts.Deadline), op: m.op})
	default:
		r.found(outcome{kind: Crash, detail: r.crashDetail(err), op: m.op})
	}
}

// dead reports a server process that has exited, or a closed connection.
func (r *run) dead() bool {
	select {
	case <-r.s.Client.Conn().Done():
		return true
	default:
	}
	if p := r.s.Client.Link().Process(); p != nil {
		select {
		case <-p.Done():
			return true
		default:
		}
	}
	return false
}

// check looks for a crash and for new violations after operation i.
func (r *run) check(i int) {
	if r.res.found == nil && r.dead() {
		r.found(outcome{kind: Crash, detail: r.crashDetail(nil), op: i})
	}
	r.violations(i)
}

// violations looks for violations since the last look.
func (r *run) violations(i int) {
	vs := r.eng.Violations()
	for _, v := range vs[r.seen:] {
		if rank(v.Severity) >= rank(r.f.opts.FailOn) {
			r.found(outcome{kind: Violation, rule: v.Rule, detail: v.Rule + ": " + v.Message, op: i})
			break
		}
	}
	r.seen = len(vs)
}

// finish waits for diagnostics to settle and shuts the server down.
func (r *run) finish(ctx context.Context, last int) {
	sctx, stop := context.WithTimeout(ctx, r.f.opts.Settle)
	_, err := r.s.Client.SettleDiagnostics(sctx, diagstore.SettleOptions{Quiet: settleQuiet, IgnoreProgress: true})
	stop()
	if _, unsettled := errors.AsType[*diagstore.NotSettledError](err); unsettled && !r.dead() {
		r.found(outcome{kind: Unsettled, detail: fmt.Sprintf("diagnostics still changed after %s", r.f.opts.Settle), op: last})
	}
	if r.res.found != nil {
		r.s.Abort(ctx)
		return
	}
	cctx, stop := context.WithTimeout(ctx, 2*r.f.opts.Deadline)
	defer stop()
	st, err := r.s.Close(cctx)
	if st.Known {
		r.eng.ObserveExit(st.Code)
	}
	switch {
	case err == nil:
	case errors.Is(err, context.DeadlineExceeded) && !r.dead():
		r.found(outcome{kind: Hang, detail: "shutdown got no answer", op: last})
		r.s.Abort(ctx)
	default:
		r.found(outcome{kind: Crash, detail: r.crashDetail(err), op: last})
	}
	r.violations(last)
}

// settleQuiet is how long diagnostics must stay unchanged at the end of
// a run.
const settleQuiet = 200 * time.Millisecond

func (r *run) crashDetail(err error) string {
	msg := "the server went away"
	if p := r.s.Client.Link().Process(); p != nil {
		select {
		case <-p.Done():
			msg = fmt.Sprintf("the server exited with code %d", p.ExitCode())
		case <-time.After(time.Second):
		}
	}
	if line := r.stderr.panicLine(); line != "" {
		return msg + ": " + line
	}
	if err != nil {
		return msg + ": " + err.Error()
	}
	return msg
}

func rank(s engine.Severity) int {
	switch s {
	case engine.SeverityError:
		return 3
	case engine.SeverityWarning:
		return 2
	case engine.SeverityInfo:
		return 1
	}
	return 0
}

// tail keeps the last few kilobytes of the server's stderr.
type tail struct {
	b  []byte
	mu sync.Mutex
}

const tailSize = 8 << 10

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > tailSize {
		t.b = t.b[len(t.b)-tailSize:]
	}
	return len(p), nil
}

// panicLine finds the line a crashing runtime prints first, such as
// Go's "panic: ...", or else the last line.
func (t *tail) panicLine() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var last string
	for line := range strings.Lines(string(t.b)) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "panic:") || strings.HasPrefix(line, "fatal error:") {
			return line
		}
		if line != "" {
			last = line
		}
	}
	return last
}
