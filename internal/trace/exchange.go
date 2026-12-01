package trace

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"strings"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
)

// Exchange is one message the client sent and, when it was a request the
// server answered, that answer.
type Exchange struct {
	Message  *jsonrpc.Message
	Response *jsonrpc.Message
	Seq      uint64
}

// Session is a recording seen from the client's side: what it sent, in
// order, and how it answered the server's own requests.
type Session struct {
	// Answers holds the client's answers to server requests, by the
	// method of the request, in the order they were sent.
	Answers map[string][]*jsonrpc.Message
	// Root is the workspace root URI the client sent in initialize,
	// without a trailing slash, or "" when it sent none.
	Root string
	Sent []Exchange
}

// Exchanges pairs every client message with its answer. Entries whose
// body did not decode are skipped: they carry nothing to send again.
func Exchanges(rec *Recording) (*Session, error) {
	s := &Session{Answers: map[string][]*jsonrpc.Message{}}
	pending := map[string]int{}       // client request id -> index in Sent
	serverReqs := map[string]string{} // server request id -> method
	for _, e := range rec.Entries {
		if len(e.Message) == 0 {
			continue
		}
		m, err := jsonrpc.DecodeMessage(e.Message)
		if err != nil {
			continue
		}
		switch k := m.Kind(); {
		case e.From == Client && k != jsonrpc.KindResponse:
			if k == jsonrpc.KindRequest {
				pending[m.ID.String()] = len(s.Sent)
			}
			if m.Method == "initialize" {
				s.Root = rootOf(m.Params)
			}
			s.Sent = append(s.Sent, Exchange{Message: m, Seq: e.Seq})
		case e.From == Client && m.ID != nil:
			if method, ok := serverReqs[m.ID.String()]; ok {
				s.Answers[method] = append(s.Answers[method], m)
			}
		case k == jsonrpc.KindRequest:
			serverReqs[m.ID.String()] = m.Method
		case k == jsonrpc.KindResponse && m.ID != nil:
			if i, ok := pending[m.ID.String()]; ok && s.Sent[i].Response == nil {
				s.Sent[i].Response = m
			}
		}
	}
	if len(s.Sent) == 0 {
		return nil, errors.New("the recording holds no message from the client")
	}
	return s, nil
}

// rootOf reads the workspace root from initialize params: rootUri, then
// the first workspace folder, then rootPath.
func rootOf(params jsontext.Value) string {
	var p struct {
		RootURI          string `json:"rootUri"`
		RootPath         string `json:"rootPath"`
		WorkspaceFolders []struct {
			URI string `json:"uri"`
		} `json:"workspaceFolders"`
	}
	if json.Unmarshal(params, &p) != nil {
		return ""
	}
	root := p.RootURI
	if root == "" && len(p.WorkspaceFolders) > 0 {
		root = p.WorkspaceFolders[0].URI
	}
	if root == "" && strings.HasPrefix(p.RootPath, "/") {
		root = "file://" + p.RootPath
	}
	return strings.TrimSuffix(root, "/")
}

// Rebase replaces the URI from with to in every string of v where from
// stands as a whole URI or a prefix of one, such as from + "/main.lab"
// or from + "#3", but not from + "x". Keys are left alone.
func Rebase(v any, from, to string) any {
	if from == "" || from == to {
		return v
	}
	return MapStrings(v, func(s string) string { return rebaseString(s, from, to) })
}

func rebaseString(s, from, to string) string {
	if !strings.Contains(s, from) {
		return s
	}
	var b strings.Builder
	for {
		i := strings.Index(s, from)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		end := i + len(from)
		b.WriteString(s[:i])
		if end < len(s) && continuesURI(s[end]) {
			b.WriteString(from)
		} else {
			b.WriteString(to)
		}
		s = s[end:]
	}
}

// continuesURI reports a byte that would make the match part of a longer
// path segment.
func continuesURI(c byte) bool {
	return c == '-' || c == '_' || c == '.' || c == '%' || c == '~' ||
		'0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// MapStrings applies fn to every string value inside a decoded JSON
// value, in place where it can, and returns the result.
func MapStrings(v any, fn func(string) string) any {
	switch t := v.(type) {
	case string:
		return fn(t)
	case []any:
		for i := range t {
			t[i] = MapStrings(t[i], fn)
		}
	case map[string]any:
		for k := range t {
			t[k] = MapStrings(t[k], fn)
		}
	}
	return v
}

// Decode reads a raw JSON value into the plain data model: maps,
// slices, strings, float64s, bools, and nil. An empty value is nil.
func Decode(raw jsontext.Value) (any, error) {
	if len(raw) == 0 {
		raw = jsontext.Value("null")
	}
	var v any
	err := json.Unmarshal(raw, &v)
	return v, err
}

// Volatile are the JSON paths whose values a server may change from one
// run to the next without its answer meaning anything else: the opaque
// data it attaches for a later resolve, and result ids.
var Volatile = []string{
	"$.data",
	"$[*].data",
	"$.items[*].data",
	"$.resultId",
	"$.items[*].resultId",
}
