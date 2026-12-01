package perf

import (
	"context"
	"runtime/pprof"
	"sync"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/process"
	"github.com/phillarmonic/lspdev/internal/procstats"
)

// exitWait bounds how long a finished session waits for its server to be
// reaped before its memory is read.
const exitWait = 2 * time.Second

// Collector gathers measurements from every session a workload opens. It
// is a session.Monitor. Sessions that begin while it is not recording,
// such as warmup runs, are not measured.
type Collector struct {
	methods   map[string][]time.Duration
	startup   []time.Duration
	firstDiag []time.Duration
	mu        sync.Mutex
	peakRSS   uint64
	sessions  int
	recording bool
}

// NewCollector returns a collector that is recording.
func NewCollector() *Collector {
	return &Collector{methods: map[string][]time.Duration{}, recording: true}
}

// Record turns measuring on or off for the sessions that begin next.
func (c *Collector) Record(on bool) {
	c.mu.Lock()
	c.recording = on
	c.mu.Unlock()
}

// sessionClock is what one session needs to pair requests with answers.
type sessionClock struct {
	sent     map[string]sent
	open     time.Duration
	opened   bool
	measured bool
}

type sent struct {
	method string
	at     time.Duration
}

// Begin starts measuring one session.
func (c *Collector) Begin() (jsonrpc.Tap, func(session.Timing, *process.Proc)) {
	c.mu.Lock()
	on := c.recording
	c.mu.Unlock()
	if !on {
		return nil, func(session.Timing, *process.Proc) {}
	}
	var mu sync.Mutex
	sc := &sessionClock{sent: map[string]sent{}}
	tap := func(ev jsonrpc.Event) {
		m := ev.Message
		if m == nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch {
		case ev.Direction == jsonrpc.Outbound && m.Kind() == jsonrpc.KindRequest:
			sc.sent[m.ID.String()] = sent{method: m.Method, at: ev.Elapsed}
		case ev.Direction == jsonrpc.Outbound && m.Method == "textDocument/didOpen" && !sc.opened:
			sc.opened, sc.open = true, ev.Elapsed
		case ev.Direction == jsonrpc.Inbound && m.Method == "textDocument/publishDiagnostics" && sc.opened && !sc.measured:
			sc.measured = true
			c.add(&c.firstDiag, ev.Elapsed-sc.open)
		case ev.Direction == jsonrpc.Inbound && m.Kind() == jsonrpc.KindResponse && m.ID != nil:
			if req, ok := sc.sent[m.ID.String()]; ok {
				delete(sc.sent, m.ID.String())
				c.latency(req.method, ev.Elapsed-req.at)
			}
		}
	}
	end := func(t session.Timing, proc *process.Proc) {
		var rss uint64
		if proc != nil {
			select {
			case <-proc.Done():
				rss, _ = procstats.Peak(proc.State())
			case <-time.After(exitWait):
			}
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		c.sessions++
		if t.Initialize > 0 {
			c.startup = append(c.startup, t.Connect+t.Initialize)
		}
		c.peakRSS = max(c.peakRSS, rss)
	}
	return tap, end
}

func (c *Collector) add(to *[]time.Duration, d time.Duration) {
	c.mu.Lock()
	*to = append(*to, d)
	c.mu.Unlock()
}

// latency records one answer, under a pprof label naming its method so a
// CPU profile of a bench run shows where lspdev's own time went.
func (c *Collector) latency(method string, d time.Duration) {
	pprof.Do(context.Background(), pprof.Labels("lspdev.method", method), func(context.Context) {
		c.mu.Lock()
		c.methods[method] = append(c.methods[method], d)
		c.mu.Unlock()
	})
}

// Report summarizes what has been measured so far.
func (c *Collector) Report() *Report {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := &Report{
		Sessions:         c.sessions,
		Startup:          Summarize(c.startup),
		FirstDiagnostics: Summarize(c.firstDiag),
		Methods:          make(map[string]Summary, len(c.methods)),
		PeakRSS:          c.peakRSS,
	}
	for m, ds := range c.methods {
		r.Methods[m] = Summarize(ds)
	}
	return r
}

// Report is what a workload measured. Startup runs from starting the
// server to the initialize answer; first diagnostics from the first
// didOpen to the first publishDiagnostics. Methods covers each request
// lspdev sent, by method, including initialize and shutdown.
type Report struct {
	Methods          map[string]Summary `json:"methods"`
	Startup          Summary            `json:"startup"`
	FirstDiagnostics Summary            `json:"firstDiagnostics"`
	Sessions         int                `json:"sessions"`
	// PeakRSS is the largest peak resident set of any server process, in
	// bytes, or zero when the platform does not record it or lspdev did
	// not start the server.
	PeakRSS uint64 `json:"peakRssBytes,omitzero"`
}
