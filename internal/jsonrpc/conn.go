package jsonrpc

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

// ErrClosed fails requests that were pending when the connection closed.
var ErrClosed = errors.New("jsonrpc: connection closed")

// Handler answers a request or receives a notification from the peer. For
// a notification the result is ignored. ctx is cancelled when the peer
// sends $/cancelRequest for the request or the connection closes.
type Handler func(ctx context.Context, m *Message) (result any, err error)

// Options configure a Conn.
type Options struct {
	// Handler serves inbound requests and notifications. A nil handler
	// answers every request with MethodNotFound.
	Handler Handler
	// Tap, when set, sees every inbound and outbound frame.
	Tap Tap
	// RequestTimeout bounds each Call whose context has no deadline.
	RequestTimeout time.Duration
	// MaxBodySize overrides DefaultMaxBodySize.
	MaxBodySize int64
}

// Conn is one JSON-RPC connection over a byte stream.
type Conn struct {
	start    time.Time
	rwc      io.ReadWriteCloser
	err      error
	reader   *Reader
	pending  map[string]chan *Message
	inflight map[string]context.CancelFunc
	done     chan struct{}
	opts     Options
	handlers sync.WaitGroup
	nextID   atomic.Int64
	seq      atomic.Uint64
	mu       sync.Mutex
	wmu      sync.Mutex
	closing  bool
}

// NewConn starts reading from rwc. Close the Conn to stop it.
func NewConn(rwc io.ReadWriteCloser, opts Options) *Conn {
	c := &Conn{
		start:    time.Now(),
		rwc:      rwc,
		reader:   NewReader(rwc),
		opts:     opts,
		pending:  map[string]chan *Message{},
		inflight: map[string]context.CancelFunc{},
		done:     make(chan struct{}),
	}
	if opts.MaxBodySize > 0 {
		c.reader.SetMaxBodySize(opts.MaxBodySize)
	}
	go c.readLoop()
	return c
}

// Done is closed once the connection has shut down.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Err returns why the connection shut down, after Done is closed.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Close shuts the connection down, fails every pending request with
// ErrClosed, and waits for the read loop and in-flight handlers to return.
func (c *Conn) Close() error {
	c.mu.Lock()
	c.closing = true
	c.mu.Unlock()
	err := c.rwc.Close()
	<-c.done
	return err
}

// Call sends a request and waits for its response. When ctx ends first, it
// sends $/cancelRequest for the id and returns the context's error. A
// response carrying an error returns it as *ResponseError along with the
// message.
func (c *Conn) Call(ctx context.Context, method string, params any) (*Message, error) {
	if _, ok := ctx.Deadline(); !ok && c.opts.RequestTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.opts.RequestTimeout)
		defer cancel()
	}
	raw, err := rawParams(params)
	if err != nil {
		return nil, fmt.Errorf("encode %s params: %w", method, err)
	}
	id := NumberID(c.nextID.Add(1))
	ch := make(chan *Message, 1)
	c.mu.Lock()
	if c.closing || c.err != nil {
		c.mu.Unlock()
		return nil, ErrClosed
	}
	c.pending[id.String()] = ch
	c.mu.Unlock()

	if err := c.send(&Message{ID: &id, Method: method, Params: raw}); err != nil {
		c.forget(id)
		return nil, err
	}
	select {
	case m, ok := <-ch:
		if !ok {
			return nil, ErrClosed
		}
		if m.Error != nil {
			return m, m.Error
		}
		if m.Result == nil {
			// A response with neither result nor error breaks the
			// protocol; callers read it as null rather than failing to
			// decode an empty result. The copy leaves observers' view intact.
			nm := *m
			nm.Result = jsontext.Value("null")
			return &nm, nil
		}
		return m, nil
	case <-ctx.Done():
		c.forget(id)
		// Best effort: the peer may already be gone.
		_ = c.Notify(context.WithoutCancel(ctx), "$/cancelRequest", map[string]any{"id": id})
		return nil, fmt.Errorf("%s: %w", method, ctx.Err())
	}
}

// Notify sends a notification.
func (c *Conn) Notify(_ context.Context, method string, params any) error {
	raw, err := rawParams(params)
	if err != nil {
		return fmt.Errorf("encode %s params: %w", method, err)
	}
	return c.send(&Message{Method: method, Params: raw})
}

func (c *Conn) forget(id ID) {
	c.mu.Lock()
	delete(c.pending, id.String())
	c.mu.Unlock()
}

// send writes one message under the write lock.
func (c *Conn) send(m *Message) error {
	body, err := EncodeMessage(m)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	// Observe before writing: once the frame is out, the peer's reply can
	// reach the tap from the read loop, and it must not arrive first.
	frame := EncodeFrame(body)
	c.observe(Outbound, m, frame, nil)
	if _, err := c.rwc.Write(frame); err != nil {
		return fmt.Errorf("write %s: %w", m.Kind(), err)
	}
	return nil
}

func (c *Conn) observe(dir Direction, m *Message, raw []byte, anomalies []Anomaly) {
	if c.opts.Tap == nil {
		return
	}
	c.opts.Tap(Event{
		Direction: dir,
		Seq:       c.seq.Add(1),
		Elapsed:   time.Since(c.start),
		Raw:       raw,
		Anomalies: anomalies,
		Message:   m,
	})
}

func (c *Conn) readLoop() {
	ctx, cancel := context.WithCancel(context.Background())
	err := c.readFrames(ctx)
	cancel()
	c.handlers.Wait()
	c.mu.Lock()
	if c.closing && (errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe)) {
		err = ErrClosed
	}
	c.err = err
	for id, ch := range c.pending {
		close(ch)
		delete(c.pending, id)
	}
	c.mu.Unlock()
	close(c.done)
}

func (c *Conn) readFrames(ctx context.Context) error {
	for {
		f, err := c.reader.Read()
		if err != nil {
			if f != nil && len(f.Raw) > 0 {
				c.observe(Inbound, nil, f.Raw, f.Anomalies)
			}
			c.mu.Lock()
			closing := c.closing
			c.mu.Unlock()
			if closing {
				return ErrClosed
			}
			return err
		}
		m, derr := DecodeMessage(f.Body)
		if derr != nil {
			m = nil
		}
		c.observe(Inbound, m, f.Raw, f.Anomalies)
		if m != nil {
			c.dispatch(ctx, m)
		}
	}
}

func (c *Conn) dispatch(ctx context.Context, m *Message) {
	switch m.Kind() {
	case KindResponse:
		if m.ID == nil {
			return
		}
		c.mu.Lock()
		ch, ok := c.pending[m.ID.String()]
		delete(c.pending, m.ID.String())
		c.mu.Unlock()
		if ok {
			ch <- m
		}
	case KindNotification:
		if m.Method == "$/cancelRequest" {
			c.cancelInflight(m)
			return
		}
		if c.opts.Handler != nil {
			_, _ = c.opts.Handler(ctx, m)
		}
	case KindRequest:
		reqCtx, cancel := context.WithCancel(ctx)
		key := m.ID.String()
		c.mu.Lock()
		c.inflight[key] = cancel
		c.mu.Unlock()
		c.handlers.Go(func() {
			defer func() {
				c.mu.Lock()
				delete(c.inflight, key)
				c.mu.Unlock()
				cancel()
			}()
			c.reply(reqCtx, m)
		})
	case KindInvalid:
	}
}

func (c *Conn) cancelInflight(m *Message) {
	var p struct {
		ID ID `json:"id"`
	}
	if json.Unmarshal(m.Params, &p) != nil {
		return
	}
	c.mu.Lock()
	cancel, ok := c.inflight[p.ID.String()]
	c.mu.Unlock()
	if ok {
		cancel()
	}
}

func (c *Conn) reply(ctx context.Context, m *Message) {
	resp := &Message{ID: m.ID}
	if c.opts.Handler == nil {
		resp.Error = &ResponseError{Code: CodeMethodNotFound, Message: "method not found: " + m.Method}
		_ = c.send(resp)
		return
	}
	result, err := c.opts.Handler(ctx, m)
	if err != nil {
		var re *ResponseError
		if !errors.As(err, &re) {
			re = &ResponseError{Code: CodeInternalError, Message: err.Error()}
		}
		resp.Error = re
	} else if resp.Result, err = rawParams(result); err != nil || resp.Result == nil {
		resp.Result = []byte("null")
	}
	_ = c.send(resp)
}
