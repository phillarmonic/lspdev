package proxy

import (
	"bytes"
	"context"
	"io"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/transport"
)

// syncBuffer is a bytes.Buffer safe for a writer and a reader.
type syncBuffer struct {
	b  bytes.Buffer
	mu sync.Mutex
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) Bytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return bytes.Clone(s.b.Bytes())
}

func frame(body string) string {
	return "Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
}

// lfFrame ends its header lines with a bare LF.
func lfFrame(body string) string {
	return "Content-Length: " + strconv.Itoa(len(body)) + "\n\n" + body
}

// Every kind of frame a careless peer writes: stray bytes, LF headers,
// a body that is not JSON, an unknown header, a frame with no
// Content-Length, non-ASCII text, and a large body.
var (
	editorBytes = frame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{}}}`) +
		"\r\n" +
		lfFrame(`{"jsonrpc":"2.0","method":"initialized" }`) +
		frame(`{nope`) +
		"X-Trace: on\r\n" + frame(`{"jsonrpc":"2.0","method":"$/x","params":"café 𝄞"}`) +
		"X-Only: header\r\n\r\n" +
		frame(`{"jsonrpc":"2.0","method":"big","params":"`+strings.Repeat("é", 70000)+`"}`)
	serverBytes = "log line on stdout\n" +
		frame(`{"jsonrpc":"2.0","id":1,"result":{"capabilities":{}}}`) +
		lfFrame(`{"jsonrpc":"2.0","method":"window/logMessage"}`) +
		frame(`{"jsonrpc":"2.0","method":"x","params":"`+strings.Repeat("𝄞", 30000)+`"}`)
)

// scripted is a server that reads want bytes and writes script, then
// closes its end.
func scripted(want int, script string, got *syncBuffer) transport.Serve {
	return func(_ context.Context, stream io.ReadWriteCloser) error {
		var wg sync.WaitGroup
		wg.Go(func() { _, _ = io.CopyN(got, stream, int64(want)) })
		_, _ = io.WriteString(stream, script)
		wg.Wait()
		return stream.Close()
	}
}

type events struct {
	list []jsonrpc.Event
	mu   sync.Mutex
}

func (e *events) tap(ev jsonrpc.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, ev)
}

func TestPassthroughIsByteExact(t *testing.T) {
	var atServer, atEditor syncBuffer
	link := transport.Pipe(t.Context(), scripted(len(editorBytes), serverBytes, &atServer))
	inR, inW := io.Pipe()
	go func() { _, _ = io.WriteString(inW, editorBytes) }()
	var seen events
	res := Run(t.Context(), inR, &atEditor, link, Options{Tap: seen.tap})

	if got := atServer.Bytes(); string(got) != editorBytes {
		t.Fatalf("server got %d bytes, editor sent %d; first difference at %d", len(got), len(editorBytes), diffAt(got, editorBytes))
	}
	if got := atEditor.Bytes(); string(got) != serverBytes {
		t.Fatalf("editor got %d bytes, server sent %d; first difference at %d", len(got), len(serverBytes), diffAt(got, serverBytes))
	}
	if res.Ended != ServerEnded {
		t.Errorf("ended by %s", res.Ended)
	}
	// Every byte the tap saw, in order per direction, is the stream.
	var up, down []byte
	var undecoded int
	for i, ev := range seen.list {
		if ev.Seq != uint64(i+1) {
			t.Fatalf("event %d has seq %d", i, ev.Seq)
		}
		if ev.Direction == jsonrpc.Outbound {
			up = append(up, ev.Raw...)
		} else {
			down = append(down, ev.Raw...)
		}
		if ev.Message == nil {
			undecoded++
		}
	}
	if string(up) != editorBytes || string(down) != serverBytes {
		t.Fatal("the tap's frames do not add up to the streams")
	}
	if res.Frames != uint64(len(seen.list)) || undecoded < 2 {
		t.Fatalf("frames %d, events %d, undecoded %d", res.Frames, len(seen.list), undecoded)
	}
}

func diffAt(a []byte, b string) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

func TestServerCrashEndsTheSession(t *testing.T) {
	half := "Content-Length: 50\r\n\r\n{\"jsonrpc\""
	crash := func(_ context.Context, stream io.ReadWriteCloser) error {
		_, _ = io.WriteString(stream, half)
		return stream.Close()
	}
	var atEditor syncBuffer
	inR, inW := io.Pipe()
	defer func() { _ = inW.Close() }()
	done := make(chan Result, 1)
	go func() { done <- Run(t.Context(), inR, &atEditor, transport.Pipe(t.Context(), crash), Options{}) }()
	select {
	case res := <-done:
		if res.Ended != ServerEnded || string(atEditor.Bytes()) != half {
			t.Fatalf("%+v, editor got %q", res, atEditor.Bytes())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the proxy outlived its server")
	}
	// The editor's side is closed too, so a blocked editor write ends.
	if _, err := inW.Write([]byte("x")); err == nil {
		t.Error("editor stream still open")
	}
}

func TestEditorDisconnectStopsTheServer(t *testing.T) {
	var atServer syncBuffer
	stopped := make(chan struct{})
	serve := func(ctx context.Context, stream io.ReadWriteCloser) error {
		defer close(stopped)
		_, _ = io.Copy(&atServer, stream)
		<-ctx.Done()
		return nil
	}
	inR, inW := io.Pipe()
	go func() {
		_, _ = io.WriteString(inW, frame(`{"jsonrpc":"2.0","method":"exit"}`))
		_ = inW.Close()
	}()
	res := Run(t.Context(), inR, io.Discard, transport.Pipe(t.Context(), serve), Options{ExitGrace: 50 * time.Millisecond})
	if res.Ended != EditorEnded {
		t.Fatalf("ended by %s", res.Ended)
	}
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("server still running")
	}
	if !strings.Contains(string(atServer.Bytes()), `"exit"`) {
		t.Fatalf("server got %q", atServer.Bytes())
	}
}

func TestCancelStopsBothSides(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	serve := func(ctx context.Context, stream io.ReadWriteCloser) error {
		_, _ = io.Copy(io.Discard, stream)
		return nil
	}
	inR, inW := io.Pipe()
	defer func() { _ = inW.Close() }()
	done := make(chan Result, 1)
	go func() { done <- Run(ctx, inR, io.Discard, transport.Pipe(ctx, serve), Options{}) }()
	cancel()
	select {
	case res := <-done:
		if res.Ended != Cancelled {
			t.Fatalf("ended by %s", res.Ended)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancel did not stop the proxy")
	}
}

// TestNoGoroutineLeaks runs every way a session can end, then asks the
// goroutineleak profile for proxy goroutines that can never finish.
func TestNoGoroutineLeaks(t *testing.T) {
	t.Run("passthrough", TestPassthroughIsByteExact)
	t.Run("crash", TestServerCrashEndsTheSession)
	t.Run("disconnect", TestEditorDisconnectStopsTheServer)
	t.Run("cancel", TestCancelStopsBothSides)
	profile := pprof.Lookup("goroutineleak")
	if profile == nil {
		t.Fatal("goroutineleak profile unavailable")
	}
	var buf bytes.Buffer
	if err := profile.WriteTo(&buf, 1); err != nil {
		t.Fatal(err)
	}
	ours := []string{"lspdev/internal/proxy", "lspdev/internal/transport"}
	for block := range strings.SplitSeq(buf.String(), "\n\n") {
		if slices.ContainsFunc(ours, func(p string) bool { return strings.Contains(block, p) }) {
			t.Errorf("leaked goroutine:\n%s", block)
		}
	}
}
