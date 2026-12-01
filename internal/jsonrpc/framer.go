package jsonrpc

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"mime"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Header names the base protocol defines.
const (
	HeaderContentLength = "Content-Length"
	HeaderContentType   = "Content-Type"
)

// DefaultMaxBodySize bounds the Content-Length a Reader accepts.
const DefaultMaxBodySize = 64 << 20

// Errors that end a stream: the next frame cannot be located.
var (
	ErrNoContentLength = errors.New("jsonrpc: frame has no usable Content-Length")
	ErrBodyTooLarge    = errors.New("jsonrpc: Content-Length exceeds the limit")
)

// Header is one header line as it appeared on the wire.
type Header struct {
	Name  string
	Value string
}

// Frame is one message read from the stream.
type Frame struct {
	Headers []Header
	// Raw is the frame exactly as read: headers, separator, and body.
	Raw []byte
	// Body is the Content-Length bytes after the header block.
	Body      []byte
	Anomalies []Anomaly
	// Offset is the stream offset of the frame's first byte.
	Offset int64
	// BodyOffset is the stream offset of the body's first byte.
	BodyOffset int64
}

// Reader reads frames from a byte stream.
type Reader struct {
	r           *bufio.Reader
	off         int64
	maxBodySize int64
}

// NewReader returns a Reader with DefaultMaxBodySize.
func NewReader(r io.Reader) *Reader {
	return &Reader{r: bufio.NewReader(r), maxBodySize: DefaultMaxBodySize}
}

// SetMaxBodySize changes the largest Content-Length the reader accepts.
func (r *Reader) SetMaxBodySize(n int64) { r.maxBodySize = n }

// Offset returns the number of bytes consumed so far.
func (r *Reader) Offset() int64 { return r.off }

// Read returns the next frame. At a clean end of stream it returns io.EOF.
// When the stream ends or breaks mid-frame it returns the partial frame,
// with the anomaly that explains it, together with an error.
func (r *Reader) Read() (*Frame, error) {
	f := &Frame{Offset: r.off}
	length, err := r.readHeaders(f)
	if err != nil {
		return f, err
	}
	f.BodyOffset = r.off
	f.Body = make([]byte, length)
	n, err := io.ReadFull(r.r, f.Body)
	r.off += int64(n)
	f.Raw = append(f.Raw, f.Body[:n]...)
	if err != nil {
		f.Body = f.Body[:n]
		f.add(TruncatedBody, r.off, fmt.Sprintf("got %d of %d bytes", n, length))
		return f, io.ErrUnexpectedEOF
	}
	checkBody(f)
	return f, nil
}

func (f *Frame) add(kind AnomalyKind, off int64, detail string) {
	f.Anomalies = append(f.Anomalies, Anomaly{Kind: kind, Offset: off, Detail: detail})
}

// readHeaders consumes the header block and returns the Content-Length.
func (r *Reader) readHeaders(f *Frame) (int64, error) {
	length := int64(-1)
	seen := map[string]bool{}
	for {
		lineStart := r.off
		line, err := r.r.ReadBytes('\n')
		r.off += int64(len(line))
		f.Raw = append(f.Raw, line...)
		if err != nil {
			if len(f.Raw) == 0 && errors.Is(err, io.EOF) {
				return 0, io.EOF
			}
			f.add(TruncatedHeader, r.off, "stream ended inside the header block")
			return 0, io.ErrUnexpectedEOF
		}
		text, ok := bytes.CutSuffix(line, []byte("\r\n"))
		if !ok {
			text = line[:len(line)-1]
			f.add(LFSeparator, r.off-1, "")
		}
		if len(text) == 0 {
			if len(f.Headers) == 0 {
				f.add(StrayBytes, lineStart, "blank line before the headers")
				f.Offset = r.off
				continue
			}
			break
		}
		h, ok := parseHeader(f, string(text), lineStart)
		if !ok {
			if len(f.Headers) == 0 {
				f.add(StrayBytes, lineStart, fmt.Sprintf("%q", truncate(text)))
				f.Offset = r.off
			}
			continue
		}
		f.Headers = append(f.Headers, h)
		canonical := strings.ToLower(h.Name)
		if seen[canonical] {
			f.add(DuplicateHeader, lineStart, h.Name)
		}
		seen[canonical] = true
		switch canonical {
		case strings.ToLower(HeaderContentLength):
			if h.Name != HeaderContentLength {
				f.add(HeaderCase, lineStart, h.Name)
			}
			n, err := strconv.ParseInt(h.Value, 10, 64)
			if err != nil || n < 0 || strings.HasPrefix(h.Value, "+") {
				f.add(InvalidContentLength, lineStart, fmt.Sprintf("%q", h.Value))
				continue
			}
			length = n
		case strings.ToLower(HeaderContentType):
			if h.Name != HeaderContentType {
				f.add(HeaderCase, lineStart, h.Name)
			}
			checkContentType(f, h.Value, lineStart)
		default:
			f.add(UnknownHeader, lineStart, h.Name)
		}
	}
	if length < 0 {
		if !seen[strings.ToLower(HeaderContentLength)] {
			f.add(MissingContentLength, f.Offset, "")
		}
		return 0, ErrNoContentLength
	}
	if length > r.maxBodySize {
		f.add(ExcessiveContentLength, f.Offset, fmt.Sprintf("%d bytes, limit %d", length, r.maxBodySize))
		return 0, ErrBodyTooLarge
	}
	return length, nil
}

// parseHeader splits "Name: value", recording malformed forms.
func parseHeader(f *Frame, text string, off int64) (Header, bool) {
	name, value, ok := strings.Cut(text, ":")
	if !ok || name == "" || strings.ContainsAny(name, " \t") {
		f.add(MalformedHeader, off, fmt.Sprintf("%q", truncate([]byte(text))))
		return Header{}, false
	}
	if !strings.HasPrefix(value, " ") {
		f.add(MissingHeaderSpace, off+int64(len(name))+1, name)
	}
	return Header{Name: name, Value: strings.TrimSpace(value)}, true
}

func checkContentType(f *Frame, value string, off int64) {
	_, params, err := mime.ParseMediaType(value)
	if err != nil {
		f.add(MalformedHeader, off, fmt.Sprintf("Content-Type %q", value))
		return
	}
	charset, ok := params["charset"]
	switch {
	case !ok, strings.EqualFold(charset, "utf-8"):
	case strings.EqualFold(charset, "utf8"):
		f.add(LegacyCharset, off, charset)
	default:
		f.add(UnsupportedCharset, off, charset)
	}
}

// checkBody records UTF-8 and JSON problems in a complete body.
func checkBody(f *Frame) {
	if !utf8.Valid(f.Body) {
		f.add(InvalidUTF8, f.BodyOffset+int64(firstInvalidUTF8(f.Body)), "")
	}
	dec := jsontext.NewDecoder(bytes.NewReader(f.Body))
	if _, err := dec.ReadValue(); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			f.add(ContentLengthShort, f.BodyOffset+int64(len(f.Body)), "the JSON value continues past the body")
			return
		}
		f.add(InvalidJSON, f.BodyOffset+syntaxOffset(err), err.Error())
		return
	}
	end := dec.InputOffset()
	if rest := bytes.TrimLeft(f.Body[end:], " \t\r\n"); len(rest) > 0 {
		at := int64(len(f.Body) - len(rest))
		f.add(ContentLengthLong, f.BodyOffset+at, fmt.Sprintf("%d bytes after the JSON value", len(rest)))
	}
}

func syntaxOffset(err error) int64 {
	if se, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		return se.ByteOffset
	}
	return 0
}

func firstInvalidUTF8(b []byte) int {
	for i := 0; i < len(b); {
		r, size := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && size <= 1 {
			return i
		}
		i += size
	}
	return len(b)
}

func truncate(b []byte) string {
	const limit = 40
	if len(b) > limit {
		return string(b[:limit]) + "..."
	}
	return string(b)
}
