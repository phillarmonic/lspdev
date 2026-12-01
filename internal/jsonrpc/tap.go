package jsonrpc

import "time"

// Direction is which way a frame travelled.
type Direction uint8

// Directions relative to this end of the connection.
const (
	Inbound Direction = iota + 1
	Outbound
)

func (d Direction) String() string {
	if d == Inbound {
		return "inbound"
	}
	return "outbound"
}

// Event is one frame seen by a tap.
type Event struct {
	// Message is nil when the body did not decode.
	Message *Message
	// Raw is the frame exactly as it crossed the wire.
	Raw       []byte
	Anomalies []Anomaly
	// Elapsed is monotonic time since the connection started.
	Elapsed time.Duration
	// Seq numbers events from 1 in the order the connection saw them.
	Seq       uint64
	Direction Direction
}

// Tap observes every frame. It runs on the connection's goroutines, so it
// must return quickly and must not call back into the connection.
type Tap func(Event)
