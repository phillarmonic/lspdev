package jsonrpc

import (
	"io"
	"strconv"
)

// EncodeFrame frames body with a Content-Length header, exactly as the base
// protocol requires.
func EncodeFrame(body []byte) []byte {
	out := make([]byte, 0, len(body)+32)
	out = append(out, HeaderContentLength+": "...)
	out = strconv.AppendInt(out, int64(len(body)), 10)
	out = append(out, "\r\n\r\n"...)
	return append(out, body...)
}

// WriteFrame writes one framed body to w in a single Write call.
func WriteFrame(w io.Writer, body []byte) ([]byte, error) {
	frame := EncodeFrame(body)
	_, err := w.Write(frame)
	return frame, err
}
