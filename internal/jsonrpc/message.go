package jsonrpc

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
)

// Version is the only jsonrpc member value JSON-RPC 2.0 allows.
const Version = "2.0"

// ID is a request id: a number or a string.
type ID struct {
	str      string
	num      int64
	isString bool
}

// NumberID returns a numeric id.
func NumberID(n int64) ID { return ID{num: n} }

// StringID returns a string id.
func StringID(s string) ID { return ID{str: s, isString: true} }

// IsString reports whether the id is a string.
func (id ID) IsString() bool { return id.isString }

// String renders the id as it appears in JSON.
func (id ID) String() string {
	if id.isString {
		return strconv.Quote(id.str)
	}
	return strconv.FormatInt(id.num, 10)
}

// MarshalJSONTo writes the id as a number or string.
func (id ID) MarshalJSONTo(enc *jsontext.Encoder) error {
	if id.isString {
		return enc.WriteToken(jsontext.String(id.str))
	}
	return enc.WriteToken(jsontext.Int(id.num))
}

// UnmarshalJSONFrom reads a number or string id.
func (id *ID) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	tok, err := dec.ReadToken()
	if err != nil {
		return err
	}
	switch tok.Kind() {
	case '"':
		*id = StringID(tok.String())
	case '0':
		n, err := strconv.ParseInt(tok.String(), 10, 64)
		if err != nil {
			return fmt.Errorf("id %s is not an integer", tok.String())
		}
		*id = NumberID(n)
	default:
		return fmt.Errorf("id must be a number or string, got %s", tok.Kind())
	}
	return nil
}

// Error codes JSON-RPC and LSP define for the base protocol.
const (
	CodeParseError           = -32700
	CodeInvalidRequest       = -32600
	CodeMethodNotFound       = -32601
	CodeInvalidParams        = -32602
	CodeInternalError        = -32603
	CodeServerNotInitialized = -32002
	CodeUnknownErrorCode     = -32001
	CodeRequestFailed        = -32803
	CodeServerCancelled      = -32802
	CodeContentModified      = -32801
	CodeRequestCancelled     = -32800
)

// ResponseError is the error member of a response.
type ResponseError struct {
	Message string         `json:"message"`
	Data    jsontext.Value `json:"data,omitzero"`
	Code    int64          `json:"code"`
}

func (e *ResponseError) Error() string {
	return fmt.Sprintf("jsonrpc error %d: %s", e.Code, e.Message)
}

// Message is any JSON-RPC 2.0 message. Params, Result, and Data stay raw so
// callers decode them into the generated protocol types for the version in
// use.
type Message struct {
	ID      *ID            `json:"id,omitzero"`
	Error   *ResponseError `json:"error,omitzero"`
	JSONRPC string         `json:"jsonrpc"`
	Method  string         `json:"method,omitzero"`
	Params  jsontext.Value `json:"params,omitzero"`
	Result  jsontext.Value `json:"result,omitzero"`
}

// Kind classifies a message.
type Kind uint8

// Message kinds.
const (
	KindInvalid Kind = iota
	KindRequest
	KindNotification
	KindResponse
)

func (k Kind) String() string {
	return [...]string{"invalid", "request", "notification", "response"}[k]
}

// Kind tells requests, notifications, and responses apart.
func (m *Message) Kind() Kind {
	switch {
	case m.Method != "" && m.ID != nil:
		return KindRequest
	case m.Method != "":
		return KindNotification
	case m.Result != nil || m.Error != nil || m.ID != nil:
		// A message with an id and no method is a response even when it
		// lacks both result and error, so it still settles its request
		// and LSP-BASE-005 can name the defect.
		return KindResponse
	}
	return KindInvalid
}

// ErrNotJSONRPC reports a body that decodes but is not a JSON-RPC message.
var ErrNotJSONRPC = errors.New("jsonrpc: not a JSON-RPC 2.0 message")

// DecodeMessage parses a frame body.
func DecodeMessage(body []byte) (*Message, error) {
	var m Message
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, err
	}
	if m.Kind() == KindInvalid {
		return &m, ErrNotJSONRPC
	}
	return &m, nil
}

// EncodeMessage renders m deterministically.
func EncodeMessage(m *Message) ([]byte, error) {
	if m.JSONRPC == "" {
		m.JSONRPC = Version
	}
	return json.Marshal(m, json.Deterministic(true))
}

// rawParams encodes params, leaving nil as absent.
func rawParams(params any) (jsontext.Value, error) {
	if params == nil {
		return nil, nil
	}
	if v, ok := params.(jsontext.Value); ok {
		return v, nil
	}
	b, err := json.Marshal(params, json.Deterministic(true))
	return jsontext.Value(b), err
}
