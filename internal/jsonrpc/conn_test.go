package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"net"
	"runtime/pprof"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// pair connects two Conns over an in-memory pipe.
func pair(t *testing.T, client, server Options) (c, s *Conn) {
	t.Helper()
	a, b := net.Pipe()
	c, s = NewConn(a, client), NewConn(b, server)
	t.Cleanup(func() {
		_ = c.Close()
		_ = s.Close()
	})
	return c, s
}

func echo(_ context.Context, m *Message) (any, error) {
	if m.Method == "fail" {
		return nil, &ResponseError{Code: CodeInvalidParams, Message: "bad"}
	}
	return m.Params, nil
}

func TestCallCorrelatesResponses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, _ := pair(t, Options{}, Options{Handler: echo})
		var wg sync.WaitGroup
		for i := range 5 {
			wg.Go(func() {
				m, err := c.Call(t.Context(), "echo", map[string]int{"n": i})
				if err != nil {
					t.Error(err)
					return
				}
				want := `{"n":` + string(rune('0'+i)) + `}`
				if string(m.Result) != want {
					t.Errorf("call %d got %s, want %s", i, m.Result, want)
				}
			})
		}
		wg.Wait()
	})
}

func TestResponseErrorsAndUnknownMethods(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, _ := pair(t, Options{}, Options{Handler: echo})
		_, err := c.Call(t.Context(), "fail", nil)
		var re *ResponseError
		if !errors.As(err, &re) || re.Code != CodeInvalidParams {
			t.Fatalf("got %v", err)
		}
		noHandler, _ := pair(t, Options{}, Options{})
		_, err = noHandler.Call(t.Context(), "anything", nil)
		if !errors.As(err, &re) || re.Code != CodeMethodNotFound {
			t.Fatalf("got %v", err)
		}
	})
}

// blocker answers nothing until its request is cancelled, and records the
// cancellation.
type blocker struct {
	cancelled chan string
}

func (b *blocker) handle(ctx context.Context, m *Message) (any, error) {
	if m.Kind() != KindRequest {
		return struct{}{}, nil
	}
	<-ctx.Done()
	b.cancelled <- m.ID.String()
	return nil, ctx.Err()
}

func TestRequestTimeoutSendsCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &blocker{cancelled: make(chan string, 1)}
		c, _ := pair(t, Options{RequestTimeout: 5 * time.Second}, Options{Handler: b.handle})
		start := time.Now()
		_, err := c.Call(t.Context(), "slow", nil)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got %v", err)
		}
		if waited := time.Since(start); waited != 5*time.Second {
			t.Errorf("timed out after %v", waited)
		}
		synctest.Wait()
		select {
		case id := <-b.cancelled:
			if id != "1" {
				t.Errorf("server cancelled request %s", id)
			}
		default:
			t.Error("server handler was not cancelled by $/cancelRequest")
		}
	})
}

func TestCallerCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &blocker{cancelled: make(chan string, 1)}
		c, _ := pair(t, Options{}, Options{Handler: b.handle})
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			time.Sleep(time.Second)
			cancel()
		}()
		if _, err := c.Call(ctx, "slow", nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
		synctest.Wait()
		if len(b.cancelled) != 1 {
			t.Error("server handler was not cancelled")
		}
	})
}

func TestClosingFailsEveryPendingRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &blocker{cancelled: make(chan string, 8)}
		c, _ := pair(t, Options{}, Options{Handler: b.handle})
		errs := make(chan error, 3)
		for range 3 {
			go func() {
				_, err := c.Call(t.Context(), "slow", nil)
				errs <- err
			}()
		}
		synctest.Wait()
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			if err := <-errs; !errors.Is(err, ErrClosed) {
				t.Errorf("pending call got %v, want ErrClosed", err)
			}
		}
		if !errors.Is(c.Err(), ErrClosed) {
			t.Errorf("Err() = %v", c.Err())
		}
		if _, err := c.Call(t.Context(), "late", nil); !errors.Is(err, ErrClosed) {
			t.Errorf("call after close got %v", err)
		}
	})
}

// TestCloseLeaksNoGoroutines runs outside a bubble so the goroutineleak
// profile sees the real scheduler.
func TestCloseLeaksNoGoroutines(t *testing.T) {
	profile := pprof.Lookup("goroutineleak")
	if profile == nil {
		t.Fatal("goroutineleak profile unavailable")
	}
	b := &blocker{cancelled: make(chan string, 8)}
	a, p := net.Pipe()
	c, s := NewConn(a, Options{}), NewConn(p, Options{Handler: b.handle})
	errs := make(chan error, 4)
	for range 4 {
		go func() {
			_, err := c.Call(context.Background(), "slow", nil)
			errs <- err
		}()
	}
	time.Sleep(50 * time.Millisecond)
	_ = c.Close()
	_ = s.Close()
	for range 4 {
		if err := <-errs; !errors.Is(err, ErrClosed) {
			t.Errorf("pending call got %v", err)
		}
	}
	var buf bytes.Buffer
	if err := profile.WriteTo(&buf, 1); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "internal/jsonrpc.") {
		t.Errorf("leaked goroutines:\n%s", buf.String())
	}
}

func TestTapSeesBothDirectionsAndAnomalies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		var events []Event
		tap := func(e Event) {
			mu.Lock()
			events = append(events, e)
			mu.Unlock()
		}
		a, b := net.Pipe()
		c := NewConn(a, Options{Tap: tap})
		defer func() { _ = c.Close() }()
		// A hand-written peer that uses LF-only separators.
		go func() {
			r := NewReader(b)
			f, err := r.Read()
			if err != nil {
				return
			}
			m, _ := DecodeMessage(f.Body)
			body := `{"jsonrpc":"2.0","id":` + m.ID.String() + `,"result":{}}`
			_, _ = b.Write([]byte("Content-Length: " + itoa(len(body)) + "\n\n" + body))
		}()
		if _, err := c.Call(t.Context(), "ping", jsontext.Value(`{}`)); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(events) != 2 {
			t.Fatalf("%d events", len(events))
		}
		out, in := events[0], events[1]
		if out.Direction != Outbound || in.Direction != Inbound || out.Seq != 1 || in.Seq != 2 {
			t.Errorf("events %+v %+v", out, in)
		}
		if len(in.Anomalies) != 2 || in.Anomalies[0].Kind != LFSeparator {
			t.Errorf("inbound anomalies %v", in.Anomalies)
		}
		if !bytes.HasPrefix(out.Raw, []byte("Content-Length: ")) || in.Message == nil {
			t.Errorf("raw %q message %v", out.Raw, in.Message)
		}
	})
}

func TestIDs(t *testing.T) {
	for _, in := range []string{`1`, `"abc"`} {
		m, err := DecodeMessage([]byte(`{"jsonrpc":"2.0","id":` + in + `,"method":"x"}`))
		if err != nil || m.ID.String() != in || m.Kind() != KindRequest {
			t.Errorf("%s: %+v %v", in, m, err)
		}
	}
	if _, err := DecodeMessage([]byte(`{"jsonrpc":"2.0","id":1.5,"method":"x"}`)); err == nil {
		t.Error("fractional id accepted")
	}
	if _, err := DecodeMessage([]byte(`{"jsonrpc":"2.0"}`)); !errors.Is(err, ErrNotJSONRPC) {
		t.Errorf("got %v", err)
	}
	if m, err := DecodeMessage([]byte(`{"jsonrpc":"2.0","id":2}`)); err != nil || m.Kind() != KindResponse {
		t.Errorf("id-only message: %+v %v", m, err)
	}
}

func TestCallSettlesResultlessResponse(t *testing.T) {
	a, b := net.Pipe()
	client := NewConn(a, Options{})
	t.Cleanup(func() { _ = client.Close(); _ = b.Close() })
	go func() {
		r := NewReader(b)
		f, err := r.Read()
		if err != nil {
			return
		}
		m, err := DecodeMessage(f.Body)
		if err != nil {
			return
		}
		_, _ = b.Write(EncodeFrame([]byte(`{"jsonrpc":"2.0","id":` + m.ID.String() + `}`)))
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	m, err := client.Call(ctx, "x", nil)
	if err != nil || string(m.Result) != "null" {
		t.Fatalf("got %+v %v", m, err)
	}
}
