package lab

import (
	"context"
	json "encoding/json/v2"
	"strings"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// Stress faults break no single rule. They crash or wedge the server the
// way real servers fail under load, so lspdev fuzz can be shown to find
// them and shrink what it sent to a reproducer.
var (
	faultPanicOnEdit = register("stress.panic-on-edit",
		"crashes the server when a didChange inserts text containing ~")
	faultHangOnCancel = register("stress.hang-on-cancel",
		"stops answering every request once the client sends $/cancelRequest")
)

// panicMarker is the inserted text that crashes the server under
// stress.panic-on-edit.
const panicMarker = "~"

// stressTrack runs on the read loop for every inbound message, so it sees
// $/cancelRequest, which the connection handles itself.
func (s *server) stressTrack(m *jsonrpc.Message) {
	if m.Method == "$/cancelRequest" && s.faults.on(faultHangOnCancel) {
		s.hung.Store(true)
	}
}

// stressFault crashes or wedges the server when a stress fault says so.
// A wedged request waits until it is cancelled or the connection closes,
// then fails as cancelled rather than answering about a document that
// has moved on.
func (s *server) stressFault(ctx context.Context, m *jsonrpc.Message) error {
	if s.faults.on(faultPanicOnEdit) && m.Method == "textDocument/didChange" {
		// Read the inserted text, not the whole message: a document URI can
		// carry the marker, as a Windows short temp path (RUNNER~1) does,
		// and that is not an edit.
		var change struct {
			ContentChanges []struct {
				Text string `json:"text"`
			} `json:"contentChanges"`
		}
		if err := json.Unmarshal(m.Params, &change); err == nil {
			for _, c := range change.ContentChanges {
				if strings.Contains(c.Text, panicMarker) {
					panic("lab fault: stress.panic-on-edit: an edit inserted " + panicMarker)
				}
			}
		}
	}
	if m.ID != nil && m.Method != "exit" && s.hung.Load() {
		<-ctx.Done()
		return &jsonrpc.ResponseError{Code: jsonrpc.CodeRequestCancelled, Message: "lab fault: cancelled while hung"}
	}
	return nil
}
