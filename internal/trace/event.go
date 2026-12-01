package trace

import (
	"bytes"
	"encoding/json/jsontext"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// FromEvent turns a tap event into an entry. local is the side the
// tapped connection belongs to: Client for lspdev's own client, either
// side for a proxy's two connections.
func FromEvent(ev jsonrpc.Event, local Side) Entry {
	from := local
	if ev.Direction == jsonrpc.Inbound {
		from = other(local)
	}
	e := Entry{From: from, Seq: ev.Seq, ElapsedNS: int64(ev.Elapsed), Anomalies: ev.Anomalies}
	body := frameBody(ev.Raw)
	v := jsontext.Value(bytes.Clone(body))
	if err := v.Compact(); err == nil && ev.Message != nil {
		e.Message = v
	}
	if len(e.Message) == 0 || len(ev.Anomalies) > 0 {
		e.Raw = bytes.Clone(ev.Raw)
	}
	return e
}

func other(s Side) Side {
	if s == Client {
		return Server
	}
	return Client
}

// frameBody is what follows a frame's headers. A frame without the blank
// line that ends them is all body.
func frameBody(frame []byte) []byte {
	if _, after, ok := bytes.Cut(frame, []byte("\r\n\r\n")); ok {
		return after
	}
	if _, after, ok := bytes.Cut(frame, []byte("\n\n")); ok {
		return after
	}
	return frame
}
