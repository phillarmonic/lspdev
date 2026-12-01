// Package proxy runs `lspdev proxy`: an editor launches lspdev in place
// of its language server, and lspdev passes the session through while it
// records both directions and judges the server against the conformance
// rules. Nothing but the server's own bytes ever reaches the editor:
// violations go to stderr or a report file.
package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"

	json "encoding/json/v2"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all" // register the rules
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/proxy"
	"github.com/phillarmonic/lspdev/internal/trace"
)

// Options configure a proxied session.
type Options struct {
	// Stderr gets lspdev's own messages, and violations when Report is
	// nil.
	Stderr io.Writer
	// Report, when set, gets one JSON line per violation as it is found.
	Report io.Writer
	// Record, when set, gets the recording, one line per frame as it
	// crosses, so a crash keeps everything up to it.
	Record   io.Writer
	Proxy    proxy.Options
	Allow    []string
	Suppress []engine.Suppression
	Redact   bool
	Strict   bool
}

// Summary is what the session earned.
type Summary struct {
	Report *engine.Report
	Result proxy.Result
	// SentExit is true when the editor sent the exit notification.
	SentExit bool
}

// Run proxies one session between the editor (in, out) and the server t
// names. The error carries the exit class: a server that never starts is
// a connection error, one that goes away before the editor sends exit is
// too, and an error-level violation is a protocol error. Every error is
// marked rendered, because stdout belongs to the editor.
func Run(ctx context.Context, t session.Target, in io.ReadCloser, out io.Writer, opts Options) (*Summary, error) {
	s, err := run(ctx, t, in, out, opts)
	if err != nil {
		err = errclass.Rendered{Err: err}
	}
	return s, err
}

func run(ctx context.Context, t session.Target, in io.ReadCloser, out io.Writer, opts Options) (*Summary, error) {
	stderr := opts.Stderr
	if stderr == nil {
		stderr = io.Discard
	}
	sink := violationSink(stderr, opts.Report)
	eng, err := engine.New(engine.Options{
		Version:     t.Spec,
		Local:       engine.Client,
		Allow:       opts.Allow,
		Suppress:    opts.Suppress,
		Strict:      opts.Strict,
		Keep:        EditorShapeOnly,
		OnViolation: sink,
	})
	if err != nil {
		return nil, err
	}
	rec, err := newRecorder(opts.Record, t, opts.Redact, stderr)
	if err != nil {
		return nil, err
	}
	link, err := t.Link(ctx)
	if err != nil {
		return nil, err
	}
	sum := &Summary{}
	tap := opts.Proxy.Tap
	po := opts.Proxy
	po.Tap = func(ev jsonrpc.Event) {
		if ev.Direction == jsonrpc.Outbound && ev.Message != nil && ev.Message.Method == "exit" {
			sum.SentExit = true
		}
		eng.Observe(ev)
		rec.write(ev)
		if tap != nil {
			tap(ev)
		}
	}
	sum.Result = proxy.Run(ctx, in, out, link, po)
	if c := sum.Result.ExitCode; c != nil {
		eng.ObserveExit(*c)
	}
	sum.Report = eng.Report()
	c := sum.Report.Counts
	where := ""
	if opts.Record != nil {
		where = "; recorded"
	}
	_, _ = fmt.Fprintf(stderr, "lspdev proxy: %d messages, %d errors, %d warnings, %d info%s\n",
		sum.Result.Frames, c.Error, c.Warning, c.Info, where)
	var gone error
	if sum.Result.Ended == proxy.ServerEnded && !sum.SentExit {
		gone = errclass.Connection{Err: fmt.Errorf("the server closed the connection before the editor sent exit%s", exitNote(sum.Result.ExitCode))}
	}
	return sum, errors.Join(gone, rec.err(), sum.Report.Err())
}

func exitNote(code *int) string {
	if code == nil {
		return ""
	}
	return fmt.Sprintf(" (exit code %d)", *code)
}

// envelopeRules judge a message's JSON-RPC envelope and framing, not
// what the sender did with it.
var envelopeRules = []string{"LSP-BASE-001", "LSP-BASE-002", "LSP-BASE-005"}

// EditorShapeOnly keeps every violation of the server, and of the
// editor only those about the shape of what it sent: its frames and
// JSON-RPC envelope, and the metaModel (LSP-SHAPE). lspdev tests
// servers; the editor's behaviour, such as whether it answers every
// server request, is not on trial.
func EditorShapeOnly(v engine.Violation) bool {
	return v.From != engine.Client || strings.HasPrefix(v.Rule, "LSP-SHAPE-") || slices.Contains(envelopeRules, v.Rule)
}

// violationSink writes each violation as it is found: a JSON line to the
// report, or a human line to stderr.
func violationSink(stderr, report io.Writer) func(engine.Violation) {
	if report != nil {
		return func(v engine.Violation) {
			b, err := json.Marshal(v, json.Deterministic(true))
			if err == nil {
				_, _ = report.Write(append(b, '\n'))
			}
		}
	}
	return func(v engine.Violation) {
		subject := v.Method
		if subject == "" {
			subject = "session"
		}
		if v.From != 0 {
			subject += " (" + v.From.String() + ")"
		}
		_, _ = fmt.Fprintf(stderr, "lspdev proxy: %s %s %s: %s\n  %s\n", v.Severity, v.Rule, subject, v.Message, v.Citation)
	}
}

// recorder writes the recording frame by frame. A write that fails stops
// the recording, says so once, and never touches the session.
type recorder struct {
	w      *trace.Writer
	stderr io.Writer
	failed error
	redact bool
	mu     sync.Mutex
}

func newRecorder(w io.Writer, t session.Target, redact bool, stderr io.Writer) (*recorder, error) {
	r := &recorder{stderr: stderr, redact: redact}
	if w == nil {
		return r, nil
	}
	h := trace.NewHeader()
	h.Spec, h.Server, h.Redacted = t.Spec, t.Argv, redact
	tw, err := trace.NewWriter(w, h)
	if err != nil {
		return nil, errclass.Usage{Msg: "cannot write the recording", Err: err}
	}
	r.w = tw
	return r, nil
}

func (r *recorder) write(ev jsonrpc.Event) {
	if r.w == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failed != nil {
		return
	}
	e := trace.FromEvent(ev, trace.Client)
	if r.redact {
		red, err := trace.RedactEntry(e)
		if err != nil {
			r.fail(err)
			return
		}
		e = red
	}
	if err := r.w.Write(e); err != nil {
		r.fail(err)
	}
}

func (r *recorder) fail(err error) {
	r.failed = err
	_, _ = fmt.Fprintf(r.stderr, "lspdev proxy: recording stopped: %v; the session goes on\n", err)
}

func (r *recorder) err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failed == nil {
		return nil
	}
	return errclass.Internal{Err: fmt.Errorf("the recording is incomplete: %w", r.failed)}
}

// OpenFile creates a file for a recording or a report.
func OpenFile(path string) (*os.File, error) {
	// #nosec G304 -- the user names the file to write.
	f, err := os.Create(path)
	if err != nil {
		return nil, errclass.Usage{Msg: "cannot create " + path, Err: err}
	}
	return f, nil
}
