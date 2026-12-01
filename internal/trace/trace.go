// Package trace writes and reads lspdev recordings: one JSON object per
// line, a header first and then every message of an LSP session in the
// order it crossed the wire, with its direction, timing, and any framing
// anomalies. Recordings are deterministic, so writing what was read gives
// the same bytes, and can be redacted so they hold no source text while
// every position in them stays valid.
package trace

import (
	"encoding/json/jsontext"
	"time"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// Format names the file format in every header.
const Format = "lspdev-recording"

// Version is the format version this lspdev writes and reads.
const Version = 1

// Header is the first line of a recording.
type Header struct {
	// Started is when the session began, in UTC. It is informational:
	// entries carry their own monotonic times.
	Started time.Time `json:"started,omitzero"`
	Format  string    `json:"format"`
	// RunID is a UUIDv7, so recordings sort by when they began.
	RunID     string `json:"run_id"`
	Generator string `json:"generator,omitzero"`
	// Spec and Client are the LSP version and client profile, when the
	// recorder knows them. A proxy in front of a real editor knows
	// neither.
	Spec   string `json:"spec,omitzero"`
	Client string `json:"client,omitzero"`
	// Server is the server command, for a human reading the file.
	Server  []string `json:"server,omitzero"`
	Version int      `json:"version"`
	// Redacted is true when document text was masked; see Redact.
	Redacted bool `json:"redacted,omitzero"`
}

// Side is the end of the connection that sent a message.
type Side string

// Sides.
const (
	Client Side = "client"
	Server Side = "server"
)

// Entry is one message.
type Entry struct {
	From Side `json:"from"`
	// Message is the JSON body, compacted. It is empty when the body was
	// not valid JSON; Raw then holds it.
	Message jsontext.Value `json:"message,omitzero"`
	// Raw is the whole frame, headers included, exactly as it crossed the
	// wire. It is kept only when Message cannot stand for it: the frame
	// had anomalies or its body did not decode.
	Raw       []byte            `json:"raw,omitzero"`
	Anomalies []jsonrpc.Anomaly `json:"anomalies,omitzero"`
	// Redactions list the strings Redact masked.
	Redactions []Redaction `json:"redactions,omitzero"`
	// Seq numbers messages from 1 in the order the connection saw them.
	Seq uint64 `json:"seq"`
	// ElapsedNS is monotonic nanoseconds since the session started.
	ElapsedNS int64 `json:"elapsed_ns"`
}

// Elapsed is the entry's time since the session started.
func (e Entry) Elapsed() time.Duration { return time.Duration(e.ElapsedNS) }

// Recording is a whole file.
type Recording struct {
	Entries []Entry
	Header  Header
}
