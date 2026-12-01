package jsonrpc

import "fmt"

// AnomalyKind names one way a frame departs from the base protocol.
type AnomalyKind string

// Framing anomalies. Each is recorded, never silently corrected.
const (
	// LFSeparator: a header line ends in "\n" instead of "\r\n".
	LFSeparator AnomalyKind = "lf-separator"
	// StrayBytes: bytes before the first header of a frame, such as a blank
	// line or log output written to the protocol stream.
	StrayBytes AnomalyKind = "stray-bytes"
	// MalformedHeader: a header line without a "name: value" form.
	MalformedHeader AnomalyKind = "malformed-header"
	// MissingHeaderSpace: a header without the space after the colon.
	MissingHeaderSpace AnomalyKind = "missing-header-space"
	// HeaderCase: a known header spelled with different letter case.
	HeaderCase AnomalyKind = "header-case"
	// UnknownHeader: a header other than Content-Length and Content-Type.
	UnknownHeader AnomalyKind = "unknown-header"
	// DuplicateHeader: the same header twice in one frame.
	DuplicateHeader AnomalyKind = "duplicate-header"
	// MissingContentLength: a header block without Content-Length.
	MissingContentLength AnomalyKind = "missing-content-length"
	// InvalidContentLength: a Content-Length that is not a non-negative
	// decimal integer.
	InvalidContentLength AnomalyKind = "invalid-content-length"
	// ExcessiveContentLength: a Content-Length above the reader's limit.
	ExcessiveContentLength AnomalyKind = "excessive-content-length"
	// LegacyCharset: charset=utf8, which the specification accepts only for
	// backwards compatibility.
	LegacyCharset AnomalyKind = "legacy-charset"
	// UnsupportedCharset: a charset other than utf-8.
	UnsupportedCharset AnomalyKind = "unsupported-charset"
	// TruncatedHeader: the stream ended inside a header block.
	TruncatedHeader AnomalyKind = "truncated-header"
	// TruncatedBody: the stream ended before Content-Length bytes arrived.
	TruncatedBody AnomalyKind = "truncated-body"
	// InvalidUTF8: the body is not valid UTF-8.
	InvalidUTF8 AnomalyKind = "invalid-utf8"
	// InvalidJSON: the body is not a JSON value.
	InvalidJSON AnomalyKind = "invalid-json"
	// ContentLengthShort: the body ends before its JSON value does, so the
	// Content-Length is smaller than the message.
	ContentLengthShort AnomalyKind = "content-length-short"
	// ContentLengthLong: the body holds bytes after its JSON value, so the
	// Content-Length is larger than the message.
	ContentLengthLong AnomalyKind = "content-length-long"
)

// AnomalyKinds lists every kind, in declaration order.
var AnomalyKinds = []AnomalyKind{
	LFSeparator, StrayBytes, MalformedHeader, MissingHeaderSpace, HeaderCase,
	UnknownHeader, DuplicateHeader, MissingContentLength, InvalidContentLength,
	ExcessiveContentLength, LegacyCharset, UnsupportedCharset, TruncatedHeader,
	TruncatedBody, InvalidUTF8, InvalidJSON, ContentLengthShort, ContentLengthLong,
}

// Anomaly is one framing departure, located by its byte offset from the
// start of the stream.
type Anomaly struct {
	Kind   AnomalyKind `json:"kind"`
	Detail string      `json:"detail,omitzero"`
	Offset int64       `json:"offset"`
}

func (a Anomaly) String() string {
	if a.Detail == "" {
		return fmt.Sprintf("%s at byte %d", a.Kind, a.Offset)
	}
	return fmt.Sprintf("%s at byte %d: %s", a.Kind, a.Offset, a.Detail)
}
