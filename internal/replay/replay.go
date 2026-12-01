// Package replay drives a recording against a server again: it sends the
// client's messages in their recorded order with fresh request ids,
// answers the server's requests the way the client did, and compares
// every answer with the recorded one by value, so member order and the
// values a server may change between runs never count as a difference.
package replay

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/phillarmonic/lspdev/internal/jsonpath"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/trace"
	"github.com/phillarmonic/lspdev/internal/transport"
)

// DefaultRequestTimeout bounds each request when Options leaves it out.
const DefaultRequestTimeout = 10 * time.Second

// Options tune a replay.
type Options struct {
	// Root is a workspace root URI sent in place of the recorded one,
	// in every message and every expected answer. Empty keeps the
	// recorded root.
	Root string
	// Ignore lists more JSON paths, such as $.items[*].sortText, left
	// out of both answers before comparing.
	Ignore []string
	// RequestTimeout bounds each request; zero uses the default.
	RequestTimeout time.Duration
}

// Difference is one place where the live answer differs from the
// recorded one. A value missing on one side is left out of the JSON.
type Difference struct {
	Method string `json:"method"`
	// Path is a JSON pointer into the answer's result, or "/error" when
	// one side failed and the other did not, or the codes differ.
	Path     string         `json:"path"`
	Recorded jsontext.Value `json:"recorded,omitzero"`
	Live     jsontext.Value `json:"live,omitzero"`
	// Seq is the request's number in the recording.
	Seq uint64 `json:"seq"`
}

// Report is what a replay found.
type Report struct {
	// Skipped says which client messages were not sent, and why.
	Skipped     []string     `json:"skipped"`
	Differences []Difference `json:"differences"`
	// Sent counts messages sent; Compared counts the requests whose
	// answers were compared.
	Sent     int `json:"sent"`
	Compared int `json:"compared"`
}

// Run replays rec over link and closes the link when it is done. The
// error is set when the replay could not finish, such as a request the
// server never answered; the report then holds what was compared so far.
func Run(ctx context.Context, link *transport.Link, rec *trace.Recording, opts Options) (*Report, error) {
	sess, err := trace.Exchanges(rec)
	if err != nil {
		return nil, err
	}
	if opts.RequestTimeout <= 0 {
		opts.RequestTimeout = DefaultRequestTimeout
	}
	r := &replayer{sess: sess, opts: opts, report: &Report{Skipped: []string{}, Differences: []Difference{}}}
	r.answered = map[string]int{}
	conn := link.Conn(jsonrpc.Options{Handler: r.answer}) //nolint:contextcheck // the read loop lives as long as the link, not this call
	defer func() { _ = link.Close(context.WithoutCancel(ctx)) }()
	defer func() { _ = conn.Close() }()
	for _, x := range sess.Sent {
		if err = r.send(ctx, conn, x); err != nil {
			return r.report, err
		}
	}
	// After exit, give the server a moment to end on its own before the
	// link closes it.
	select {
	case <-conn.Done():
	case <-time.After(opts.RequestTimeout):
	case <-ctx.Done():
	}
	return r.report, nil
}

type replayer struct {
	sess     *trace.Session
	report   *Report
	answered map[string]int
	opts     Options
	mu       sync.Mutex
}

func (r *replayer) skip(x trace.Exchange, why string) {
	r.report.Skipped = append(r.report.Skipped, fmt.Sprintf("message %d (%s): %s", x.Seq, x.Message.Method, why))
}

func (r *replayer) send(ctx context.Context, conn *jsonrpc.Conn, x trace.Exchange) error {
	m := x.Message
	switch {
	case m.Method == "$/cancelRequest":
		r.skip(x, "its request was sent and answered in full")
		return nil
	case m.Kind() == jsonrpc.KindRequest && x.Response == nil:
		r.skip(x, "the server never answered it in the recording")
		return nil
	}
	params, err := r.rebased(m.Params)
	if err != nil {
		r.skip(x, "its params are not JSON")
		return nil
	}
	r.report.Sent++
	if m.Kind() == jsonrpc.KindNotification {
		if err = conn.Notify(ctx, m.Method, params); err != nil {
			return fmt.Errorf("message %d (%s): %w", x.Seq, m.Method, err)
		}
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, r.opts.RequestTimeout)
	defer cancel()
	live, err := conn.Call(cctx, m.Method, params)
	if re, ok := errors.AsType[*jsonrpc.ResponseError](err); ok {
		// An error answer is an answer, to compare like any other.
		live, err = &jsonrpc.Message{Error: re}, nil
	}
	if err != nil {
		return fmt.Errorf("message %d (%s): %w", x.Seq, m.Method, err)
	}
	r.report.Compared++
	r.compare(x, live)
	return nil
}

// rebased returns a raw value with the recorded root replaced, or the
// value unchanged when no new root was given.
func (r *replayer) rebased(raw jsontext.Value) (jsontext.Value, error) {
	if len(raw) == 0 || r.opts.Root == "" {
		return raw, nil
	}
	v, err := trace.Decode(raw)
	if err != nil {
		return nil, err
	}
	return encode(trace.Rebase(v, r.sess.Root, r.opts.Root))
}

var null = jsontext.Value("null")

// answer serves the server's requests with the client's recorded
// answers to the same method, in order, and null once they run out.
func (r *replayer) answer(_ context.Context, m *jsonrpc.Message) (any, error) {
	if m.Kind() != jsonrpc.KindRequest {
		return null, nil
	}
	r.mu.Lock()
	i := r.answered[m.Method]
	r.answered[m.Method] = i + 1
	r.mu.Unlock()
	recorded := r.sess.Answers[m.Method]
	if i >= len(recorded) {
		return null, nil
	}
	a := recorded[i]
	if a.Error != nil {
		return nil, a.Error
	}
	return r.rebased(a.Result)
}

func (r *replayer) compare(x trace.Exchange, live *jsonrpc.Message) {
	want, got := x.Response, live
	add := func(path string, recorded, current any) {
		d := Difference{Seq: x.Seq, Method: x.Message.Method, Path: path}
		d.Recorded, _ = encodeAbsent(recorded)
		d.Live, _ = encodeAbsent(current)
		r.report.Differences = append(r.report.Differences, d)
	}
	if want.Error != nil || got.Error != nil {
		if want.Error == nil || got.Error == nil || want.Error.Code != got.Error.Code {
			add("/error", errorValue(want), errorValue(got))
		}
		return
	}
	a, aerr := trace.Decode(want.Result)
	b, berr := trace.Decode(got.Result)
	if aerr != nil || berr != nil {
		add("", string(want.Result), string(got.Result))
		return
	}
	if r.opts.Root != "" {
		a = trace.Rebase(a, r.sess.Root, r.opts.Root)
	}
	for _, d := range diff(r.prune(a), r.prune(b)) {
		add(d.path, d.a, d.b)
	}
}

func (r *replayer) prune(v any) any {
	for _, p := range append(append([]string{}, trace.Volatile...), r.opts.Ignore...) {
		if jp, err := jsonpath.Parse(p); err == nil {
			v = jp.Remove(v)
		}
	}
	return v
}

// errorValue is what a difference shows for an answer: its error code
// and message, or that it succeeded.
func errorValue(m *jsonrpc.Message) any {
	if m.Error == nil {
		return "no error"
	}
	return map[string]any{"code": m.Error.Code, "message": m.Error.Message}
}
