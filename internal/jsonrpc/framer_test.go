package jsonrpc

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// badUTF8 has an invalid byte at body offset 6.
const badUTF8 = `{"a":"` + "\xff" + `"}`

const okBody = `{"jsonrpc":"2.0","method":"initialized","params":{}}`

func frame(body string) string {
	return "Content-Length: " + itoa(len(body)) + "\r\n\r\n" + body
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestReadCleanFrames(t *testing.T) {
	stream := frame(okBody) + frame(`{"jsonrpc":"2.0","id":1,"result":null}`)
	r := NewReader(strings.NewReader(stream))
	for i := range 2 {
		f, err := r.Read()
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if len(f.Anomalies) != 0 {
			t.Errorf("frame %d: unexpected anomalies %v", i, f.Anomalies)
		}
	}
	if _, err := r.Read(); !errors.Is(err, io.EOF) {
		t.Fatalf("want EOF, got %v", err)
	}
	if r.Offset() != int64(len(stream)) {
		t.Errorf("offset %d, want %d", r.Offset(), len(stream))
	}
}

// TestEveryAnomalyKindHasAnOffset feeds one stream per anomaly kind and
// checks the kind and the exact byte offset recorded.
func TestEveryAnomalyKindHasAnOffset(t *testing.T) {
	body := okBody
	n := itoa(len(body))
	cases := []struct {
		kind   AnomalyKind
		stream string
		offset int64
		// fatal frames end the stream with an error.
		fatal bool
	}{
		{LFSeparator, "Content-Length: " + n + "\n\r\n" + body, int64(len("Content-Length: " + n)), false},
		{StrayBytes, "\r\n" + frame(body), 0, false},
		{StrayBytes, "log line\r\n" + frame(body), 0, false},
		{MalformedHeader, "Content-Length: " + n + "\r\nno colon here\r\n\r\n" + body, int64(len("Content-Length: " + n + "\r\n")), false},
		{MissingHeaderSpace, "Content-Length:" + n + "\r\n\r\n" + body, int64(len("Content-Length:")), false},
		{HeaderCase, "content-length: " + n + "\r\n\r\n" + body, 0, false},
		{UnknownHeader, "Content-Length: " + n + "\r\nX-Debug: 1\r\n\r\n" + body, int64(len("Content-Length: " + n + "\r\n")), false},
		{DuplicateHeader, "Content-Length: " + n + "\r\nContent-Length: " + n + "\r\n\r\n" + body, int64(len("Content-Length: " + n + "\r\n")), false},
		{MissingContentLength, "Content-Type: application/vscode-jsonrpc; charset=utf-8\r\n\r\n" + body, 0, true},
		{InvalidContentLength, "Content-Length: ten\r\n\r\n" + body, 0, true},
		{ExcessiveContentLength, "Content-Length: 999999999999\r\n\r\n", 0, true},
		{LegacyCharset, "Content-Length: " + n + "\r\nContent-Type: application/vscode-jsonrpc; charset=utf8\r\n\r\n" + body, int64(len("Content-Length: " + n + "\r\n")), false},
		{UnsupportedCharset, "Content-Length: " + n + "\r\nContent-Type: application/vscode-jsonrpc; charset=latin1\r\n\r\n" + body, int64(len("Content-Length: " + n + "\r\n")), false},
		{TruncatedHeader, "Content-Length: 5", int64(len("Content-Length: 5")), true},
		{TruncatedBody, "Content-Length: 100\r\n\r\n{}", int64(len("Content-Length: 100\r\n\r\n{}")), true},
		{InvalidUTF8, frame(badUTF8), int64(len(frame(badUTF8))-len(badUTF8)) + 6, false},
		{InvalidJSON, "Content-Length: 5\r\n\r\n{x:1}", int64(len("Content-Length: 5\r\n\r\n") + 1), false},
		{ContentLengthShort, "Content-Length: 5\r\n\r\n" + body, int64(len("Content-Length: 5\r\n\r\n") + 5), false},
		{ContentLengthLong, "Content-Length: 7\r\n\r\n{} [1] ", int64(len("Content-Length: 7\r\n\r\n") + 3), false},
	}
	covered := map[AnomalyKind]bool{}
	for _, c := range cases {
		t.Run(string(c.kind), func(t *testing.T) {
			f, err := NewReader(strings.NewReader(c.stream)).Read()
			if c.fatal != (err != nil) {
				t.Fatalf("err = %v, fatal = %v", err, c.fatal)
			}
			i := slices.IndexFunc(f.Anomalies, func(a Anomaly) bool { return a.Kind == c.kind })
			if i < 0 {
				t.Fatalf("no %s in %v", c.kind, f.Anomalies)
			}
			if got := f.Anomalies[i].Offset; got != c.offset {
				t.Errorf("%s at %d, want %d (%v)", c.kind, got, c.offset, f.Anomalies)
			}
			covered[c.kind] = true
		})
	}
	for _, k := range AnomalyKinds {
		if !covered[k] {
			t.Errorf("anomaly kind %s has no test case", k)
		}
	}
}

func TestOffsetsAreAbsoluteAcrossFrames(t *testing.T) {
	first := frame(okBody)
	stream := first + "Content-Length: " + itoa(len(okBody)) + "\n\n" + okBody
	r := NewReader(strings.NewReader(stream))
	if _, err := r.Read(); err != nil {
		t.Fatal(err)
	}
	f, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	if f.Offset != int64(len(first)) {
		t.Errorf("frame offset %d, want %d", f.Offset, len(first))
	}
	want := int64(len(first) + len("Content-Length: "+itoa(len(okBody))))
	if len(f.Anomalies) != 2 || f.Anomalies[0].Kind != LFSeparator || f.Anomalies[0].Offset != want {
		t.Errorf("anomalies %v, want lf-separator at %d first", f.Anomalies, want)
	}
	if !bytes.Equal(f.Raw, []byte(stream[len(first):])) {
		t.Errorf("raw %q", f.Raw)
	}
}

func TestEncodeFrameRoundTrips(t *testing.T) {
	f, err := NewReader(bytes.NewReader(EncodeFrame([]byte(okBody)))).Read()
	if err != nil || string(f.Body) != okBody || len(f.Anomalies) != 0 {
		t.Fatalf("%+v %v", f, err)
	}
}
