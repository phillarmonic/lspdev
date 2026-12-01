// Package proxy sits between an editor and a language server and passes
// every byte through unchanged in both directions, while showing each
// frame to a tap. The editor cannot tell the proxy is there: what the
// tap does never changes what crosses the wire, and a frame is forwarded
// even when it does not parse.
package proxy

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/transport"
)

// DefaultExitGrace is how long the server gets to exit by itself after
// the editor hangs up, before the proxy stops it.
const DefaultExitGrace = 2 * time.Second

// Options configure a proxied session.
type Options struct {
	// Tap sees every frame before it is forwarded. Frames from the
	// editor are Outbound and frames from the server Inbound, as for
	// lspdev's own client. Calls never overlap, and their order is the
	// order the proxy saw the frames in.
	Tap jsonrpc.Tap
	// ExitGrace overrides DefaultExitGrace.
	ExitGrace time.Duration
}

// End says why a session ended.
type End string

// Ends.
const (
	// ServerEnded: the server closed its stream, usually because it
	// exited after the editor sent exit.
	ServerEnded End = "server"
	// EditorEnded: the editor closed its stream first.
	EditorEnded End = "editor"
	// Cancelled: the context was cancelled, as by Ctrl-C.
	Cancelled End = "cancelled"
)

// Result describes how a session went.
type Result struct {
	// ExitCode is the server's exit code when it exited by itself; nil
	// when lspdev had to stop it or did not start it.
	ExitCode *int
	Ended    End
	// Frames counts the frames seen in both directions.
	Frames uint64
}

// Run forwards frames between the editor, which reads from in and
// writes to out, and the server behind link, until one side closes or
// ctx is cancelled. It then closes link, which stops a server lspdev
// started, and in, so nothing is left running.
func Run(ctx context.Context, in io.ReadCloser, out io.Writer, link *transport.Link, opts Options) Result {
	grace := opts.ExitGrace
	if grace <= 0 {
		grace = DefaultExitGrace
	}
	p := &pumps{start: time.Now(), tap: opts.Tap}
	up, down := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(up)
		p.copy(in, link.Stream(), jsonrpc.Outbound)
	}()
	go func() {
		defer close(down)
		p.copy(link.Stream(), out, jsonrpc.Inbound)
	}()

	var res Result
	select {
	case <-down:
		res.Ended = ServerEnded
		// The stream closes a moment before the process is reaped.
		awaitExit(ctx, link, grace)
	case <-up:
		res.Ended = EditorEnded
		wait(ctx, down, grace)
	case <-ctx.Done():
		res.Ended = Cancelled
	}
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	_ = link.Close(closeCtx)
	_ = in.Close()
	<-down
	<-up
	if proc := link.Process(); proc != nil && !proc.Forced() {
		select {
		case <-proc.Done():
			code := proc.ExitCode()
			res.ExitCode = &code
		default:
		}
	}
	res.Frames = p.count()
	return res
}

func awaitExit(ctx context.Context, link *transport.Link, grace time.Duration) {
	if proc := link.Process(); proc != nil {
		wait(ctx, proc.Done(), grace)
	}
}

func wait(ctx context.Context, done <-chan struct{}, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-done:
	case <-t.C:
	case <-ctx.Done():
	}
}

type pumps struct {
	start time.Time
	tap   jsonrpc.Tap
	seq   uint64
	mu    sync.Mutex
}

// copy forwards src to dst one frame at a time. The frame reader keeps
// every byte it consumes in Frame.Raw, stray bytes and broken headers
// included, so writing Raw forwards the stream exactly. A frame that
// does not parse is still forwarded, and reading goes on after it.
func (p *pumps) copy(src io.Reader, dst io.Writer, dir jsonrpc.Direction) {
	rd := jsonrpc.NewReader(src)
	for {
		f, err := rd.Read()
		if f != nil && len(f.Raw) > 0 {
			var m *jsonrpc.Message
			if err == nil {
				if dm, derr := jsonrpc.DecodeMessage(f.Body); derr == nil {
					m = dm
				}
			}
			// Observe first, as jsonrpc.Conn does: once the frame is out,
			// the answer can come back before a late tap would run.
			p.observe(dir, m, f)
			if _, werr := dst.Write(f.Raw); werr != nil {
				return
			}
		}
		if err != nil && !errors.Is(err, jsonrpc.ErrNoContentLength) && !errors.Is(err, jsonrpc.ErrBodyTooLarge) {
			return
		}
	}
}

func (p *pumps) observe(dir jsonrpc.Direction, m *jsonrpc.Message, f *jsonrpc.Frame) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seq++
	if p.tap == nil {
		return
	}
	p.tap(jsonrpc.Event{
		Direction: dir,
		Seq:       p.seq,
		Elapsed:   time.Since(p.start),
		Raw:       f.Raw,
		Anomalies: f.Anomalies,
		Message:   m,
	})
}

func (p *pumps) count() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seq
}
