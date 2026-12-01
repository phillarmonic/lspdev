package engine

import (
	"fmt"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// Observation is one frame as a rule sees it.
type Observation struct {
	// Message is nil when the frame body did not decode.
	Message *jsonrpc.Message
	// Request is the request a response answers, or nil.
	Request *jsonrpc.Message
	Session *Session
	sink    func(Violation)
	// Method is the message's method, or for a response the method of the
	// request it answers.
	Method string
	Event  jsonrpc.Event
	// RequestSeq is the sequence number of Request.
	RequestSeq uint64
	// From is the side that sent the frame.
	From Side
	// Cancelled is true for a response to a request its sender cancelled.
	Cancelled bool
}

// Report records a violation of the running rule at a JSON pointer into
// the message, such as "/result/capabilities". An empty path means the
// whole message.
func (o *Observation) Report(path, format string, args ...any) {
	o.ReportURI("", path, format, args...)
}

// ReportURI is Report for a violation about one document, so it can be
// suppressed per URI and located in SARIF.
func (o *Observation) ReportURI(uri, path, format string, args ...any) {
	o.sink(Violation{
		Message: fmt.Sprintf(format, args...),
		Seq:     o.Event.Seq,
		From:    o.From,
		Method:  o.Method,
		Path:    path,
		URI:     uri,
	})
}

// Finish is the session as a Finisher sees it once it ends.
type Finish struct {
	Session *Session
	sink    func(Violation)
}

// Report records a violation of the running rule that belongs to the
// session as a whole. seq names the message it is about, or 0.
func (f *Finish) Report(seq uint64, method, format string, args ...any) {
	f.sink(Violation{Message: fmt.Sprintf(format, args...), Seq: seq, Method: method})
}

// ReportBy is Report for a violation one side is to blame for, such as
// a request it never answered.
func (f *Finish) ReportBy(by Side, seq uint64, method, format string, args ...any) {
	f.sink(Violation{Message: fmt.Sprintf(format, args...), Seq: seq, Method: method, From: by})
}
