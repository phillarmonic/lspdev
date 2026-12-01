package lab

import (
	"sync"
	"time"
)

// inflight tracks the client requests the server has not answered yet, so
// shutdown can answer only after every earlier request has its response
// on the wire. Requests run concurrently and jsonrpc.Conn writes a reply
// after its handler returns, so a request counts as answered when
// faultStream writes (or a fault drops) its response frame.
type inflight struct {
	open map[string]bool
	idle *sync.Cond
	mu   sync.Mutex
}

func newInflight() *inflight {
	f := &inflight{open: map[string]bool{}}
	f.idle = sync.NewCond(&f.mu)
	return f
}

func (f *inflight) begin(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.open[id] = true
}

func (f *inflight) answered(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.open, id)
	if len(f.open) == 0 {
		f.idle.Broadcast()
	}
}

// drain waits until no request is open or timeout passes. A request whose
// handler never returns must not hang shutdown forever.
func (f *inflight) drain(timeout time.Duration) {
	stop := time.AfterFunc(timeout, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		clear(f.open)
		f.idle.Broadcast()
	})
	defer stop.Stop()
	f.mu.Lock()
	defer f.mu.Unlock()
	for len(f.open) > 0 {
		f.idle.Wait()
	}
}
