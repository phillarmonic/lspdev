package process

import "sync"

// ring keeps the last max bytes written to it. A server's final words, such
// as a panic or a usage message, are at the end of its stderr, so the tail
// is what a diagnostic needs.
type ring struct {
	buf     []byte
	max     int
	start   int
	dropped int64
	mu      sync.Mutex
}

func newRing(limit int) *ring {
	if limit <= 0 {
		limit = DefaultStderrLimit
	}
	return &ring{max: limit}
}

func (r *ring) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(p)
	if n >= r.max {
		r.dropped += int64(len(r.buf) + n - r.max)
		r.buf = append(r.buf[:0], p[n-r.max:]...)
		r.start = 0
		return n, nil
	}
	for _, b := range p {
		if len(r.buf) < r.max {
			r.buf = append(r.buf, b)
			continue
		}
		r.buf[r.start] = b
		r.start = (r.start + 1) % r.max
		r.dropped++
	}
	return n, nil
}

// String returns the retained tail in write order.
func (r *ring) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]byte, 0, len(r.buf))
	out = append(out, r.buf[r.start:]...)
	out = append(out, r.buf[:r.start]...)
	return string(out)
}

// Dropped is how many leading bytes fell out of the ring.
func (r *ring) Dropped() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.dropped
}
