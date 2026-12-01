package engine

import (
	"cmp"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"slices"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// Side is an end of the connection.
type Side uint8

// Sides.
const (
	Client Side = iota + 1
	Server
)

func (s Side) String() string {
	if s == Server {
		return "server"
	}
	return "client"
}

// MarshalText writes "client" or "server".
func (s Side) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// Other is the opposite side.
func (s Side) Other() Side {
	if s == Server {
		return Client
	}
	return Server
}

// Phase is where the session is in the LSP lifecycle.
type Phase uint8

// Lifecycle phases, in order.
const (
	// PhaseStart: nothing sent yet.
	PhaseStart Phase = iota
	// PhaseInitializing: initialize sent, not answered.
	PhaseInitializing
	// PhaseInitialized: initialize answered with a result.
	PhaseInitialized
	// PhaseShutdown: shutdown sent.
	PhaseShutdown
	// PhaseExited: exit sent.
	PhaseExited
)

func (p Phase) String() string {
	return [...]string{"start", "initializing", "initialized", "shutdown", "exited"}[p]
}

// Pending is a request that has not been answered yet.
type Pending struct {
	Request *jsonrpc.Message
	Seq     uint64
	From    Side
	// Cancelled is true once its sender sent $/cancelRequest for it.
	Cancelled bool
}

type pendingKey struct {
	id   string
	from Side
}

// Session is the state the engine keeps for rules: the lifecycle phase,
// the negotiated position encoding, both capability objects, unanswered
// requests, and the documents the client has open.
type Session struct {
	docs map[string]*document.Document
	// earlier holds each document's recent texts before its current one,
	// newest first, across a close and reopen.
	earlier map[string][]Snapshot
	pending map[pendingKey]Pending
	// ExitCode is the server process's exit code once lspdev saw it exit,
	// nil when it has not or lspdev did not launch it.
	ExitCode *int
	// Version is the LSP version the session is judged against.
	Version string
	// Encoding is the negotiated position encoding, UTF-16 until the
	// initialize result says otherwise.
	Encoding document.Encoding
	// ClientCapabilities and ServerCapabilities are the raw objects from
	// initialize, nil until seen.
	ClientCapabilities jsontext.Value
	ServerCapabilities jsontext.Value
	Phase              Phase
	// Strict is Options.Strict.
	Strict bool
}

func newSession(version string, strict bool) *Session {
	return &Session{
		Strict:   strict,
		Version:  version,
		Encoding: document.UTF16,
		docs:     map[string]*document.Document{},
		earlier:  map[string][]Snapshot{},
		pending:  map[pendingKey]Pending{},
	}
}

// Document returns the client's view of an open document.
func (s *Session) Document(uri string) (*document.Document, bool) {
	d, ok := s.docs[uri]
	return d, ok
}

// Snapshot is a text a document had before its current one.
type Snapshot struct {
	Text    *document.Text
	Version int32
	// Until is the sequence number of the client message that replaced
	// it: the change, or the close.
	Until uint64
}

// Earlier returns the texts a document had before its current one,
// newest first, up to MaxEarlier of them, including those of an earlier
// open that was since closed. A server answers about the text it had,
// and the client may have moved on before the answer arrives, so a rule
// that checks a position can accept one that fits a recent text.
func (s *Session) Earlier(uri string) []Snapshot { return s.earlier[uri] }

// TextAt is the text a document had when the client message or request
// numbered seq crossed the wire, or false when it was not open then, as
// far as the recent history shows.
func (s *Session) TextAt(uri string, seq uint64) (*document.Text, bool) {
	var at *document.Text
	for _, e := range s.earlier[uri] {
		if e.Until > seq {
			at = e.Text // newest first, so the last match is the oldest
		}
	}
	if at != nil {
		return at, true
	}
	if d, ok := s.docs[uri]; ok {
		return d.Text(), true
	}
	return nil, false
}

// MaxEarlier bounds the texts Earlier keeps per document.
const MaxEarlier = 16

func (s *Session) remember(uri string, e Snapshot) {
	s.earlier[uri] = append([]Snapshot{e}, s.earlier[uri][:min(len(s.earlier[uri]), MaxEarlier-1)]...)
}

// Pending lists the unanswered requests, oldest first.
func (s *Session) Pending() []Pending {
	out := make([]Pending, 0, len(s.pending))
	for _, p := range s.pending {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Pending) int { return cmp.Compare(a.Seq, b.Seq) })
	return out
}

// update folds one message into the state. For a response it returns the
// request it answers, if any was pending.
func (s *Session) update(m *jsonrpc.Message, from Side, seq uint64) (Pending, bool) {
	switch m.Kind() {
	case jsonrpc.KindRequest:
		s.pending[pendingKey{m.ID.String(), from}] = Pending{Request: m, Seq: seq, From: from}
		s.request(m, from)
	case jsonrpc.KindNotification:
		if m.Method == "$/cancelRequest" {
			s.cancel(m, from)
		}
		if from == Client {
			s.clientNotification(m, seq)
		}
	case jsonrpc.KindResponse:
		if m.ID == nil {
			return Pending{}, false
		}
		key := pendingKey{m.ID.String(), from.Other()}
		p, ok := s.pending[key]
		if ok {
			delete(s.pending, key)
			s.response(p, m)
		}
		return p, ok
	}
	return Pending{}, false
}

// cancel marks the request a $/cancelRequest names, if it is pending.
func (s *Session) cancel(m *jsonrpc.Message, from Side) {
	var p struct {
		ID jsonrpc.ID `json:"id"`
	}
	if json.Unmarshal(m.Params, &p) != nil {
		return
	}
	key := pendingKey{p.ID.String(), from}
	if pr, ok := s.pending[key]; ok {
		pr.Cancelled = true
		s.pending[key] = pr
	}
}

func (s *Session) request(m *jsonrpc.Message, from Side) {
	if from != Client {
		return
	}
	switch m.Method {
	case "initialize":
		if s.Phase == PhaseStart {
			s.Phase = PhaseInitializing
		}
		var p struct {
			Capabilities jsontext.Value `json:"capabilities"`
		}
		if json.Unmarshal(m.Params, &p) == nil {
			s.ClientCapabilities = p.Capabilities
		}
	case "shutdown":
		s.Phase = PhaseShutdown
	}
}

func (s *Session) response(p Pending, m *jsonrpc.Message) {
	if p.From != Client || p.Request.Method != "initialize" || m.Error != nil {
		return
	}
	s.Phase = max(s.Phase, PhaseInitialized)
	var res struct {
		Capabilities jsontext.Value `json:"capabilities"`
	}
	if json.Unmarshal(m.Result, &res) != nil {
		return
	}
	s.ServerCapabilities = res.Capabilities
	var caps struct {
		PositionEncoding string `json:"positionEncoding"`
	}
	if json.Unmarshal(res.Capabilities, &caps) == nil {
		if enc, err := document.ParseEncoding(caps.PositionEncoding); err == nil {
			s.Encoding = enc
		}
	}
}

// clientNotification tracks exit and document synchronization. A
// notification that does not decode leaves the state alone; judging it is
// the shape rules' job.
func (s *Session) clientNotification(m *jsonrpc.Message, seq uint64) {
	switch m.Method {
	case "exit":
		s.Phase = PhaseExited
	case "textDocument/didOpen":
		var p lsp318.DidOpenTextDocumentParams
		if json.Unmarshal(m.Params, &p) == nil {
			item := p.TextDocument
			s.docs[string(item.URI)] = document.New(string(item.URI), string(item.LanguageID), item.Version, item.Text, s.Encoding)
		}
	case "textDocument/didChange":
		var p lsp318.DidChangeTextDocumentParams
		if json.Unmarshal(m.Params, &p) != nil {
			return
		}
		if d, ok := s.docs[string(p.TextDocument.URI)]; ok {
			before := Snapshot{Text: d.Text(), Version: d.Version, Until: seq}
			if d.ApplyChanges(p.TextDocument.Version, changes(p.ContentChanges)) == nil {
				s.remember(d.URI, before)
			}
		}
	case "textDocument/didClose":
		var p lsp318.DidCloseTextDocumentParams
		if json.Unmarshal(m.Params, &p) == nil {
			if d, ok := s.docs[string(p.TextDocument.URI)]; ok {
				s.remember(d.URI, Snapshot{Text: d.Text(), Version: d.Version, Until: seq})
			}
			delete(s.docs, string(p.TextDocument.URI))
		}
	}
}

func changes(events []lsp318.TextDocumentContentChangeEvent) []document.Change {
	out := make([]document.Change, 0, len(events))
	for _, e := range events {
		switch v := e.Value.(type) {
		case lsp318.TextDocumentContentChangePartial:
			r := document.Range{
				Start: document.Position{Line: v.Range.Start.Line, Character: v.Range.Start.Character},
				End:   document.Position{Line: v.Range.End.Line, Character: v.Range.End.Character},
			}
			out = append(out, document.Change{Range: &r, Text: v.Text})
		case lsp318.TextDocumentContentChangeWholeDocument:
			out = append(out, document.Change{Text: v.Text})
		}
	}
	return out
}
