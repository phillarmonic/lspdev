package jsonrpc

import (
	"bytes"
	"testing"
)

// FuzzReader feeds arbitrary bytes to the framer. It must never panic,
// every anomaly must point inside the bytes consumed, and the raw frames
// must account for every consumed byte.
func FuzzReader(f *testing.F) {
	f.Add([]byte(frame(okBody)))
	f.Add([]byte("Content-Length: 2\n\n{}"))
	f.Add([]byte("Content-Length: 3\r\nContent-Type: x; charset=utf8\r\n\r\n[1]"))
	f.Add([]byte("junk\r\n\r\nContent-Length: 999\r\n\r\n{"))
	f.Add([]byte("Content-Length: -1\r\n\r\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		r := NewReader(bytes.NewReader(data))
		r.SetMaxBodySize(1 << 16)
		var raw int64
		for range 64 {
			start := r.Offset()
			fr, err := r.Read()
			if fr != nil {
				raw += int64(len(fr.Raw))
				for _, a := range fr.Anomalies {
					if a.Offset < start || a.Offset > r.Offset() {
						t.Fatalf("%s at %d outside [%d,%d]", a.Kind, a.Offset, start, r.Offset())
					}
				}
			}
			if err != nil {
				break
			}
		}
		if raw != r.Offset() {
			t.Fatalf("raw frames hold %d bytes, reader consumed %d", raw, r.Offset())
		}
	})
}

// FuzzEncodeFrame checks that any body survives framing unchanged and that
// framing itself never introduces a header anomaly.
func FuzzEncodeFrame(f *testing.F) {
	f.Add([]byte(okBody))
	f.Add([]byte(""))
	f.Fuzz(func(t *testing.T, body []byte) {
		fr, err := NewReader(bytes.NewReader(EncodeFrame(body))).Read()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(fr.Body, body) {
			t.Fatalf("body changed")
		}
		for _, a := range fr.Anomalies {
			if a.Offset < fr.BodyOffset {
				t.Fatalf("framing introduced %v", a)
			}
		}
	})
}
