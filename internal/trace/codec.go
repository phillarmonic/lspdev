package trace

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
	"uuid"

	"github.com/phillarmonic/lspdev/internal/version"
)

// NewHeader starts a header with a fresh run ID and the current time.
func NewHeader() Header {
	return Header{
		Format:    Format,
		Version:   Version,
		RunID:     uuid.NewV7().String(),
		Generator: "lspdev " + version.Current().Version,
		Started:   time.Now().UTC(),
	}
}

// line encodes one value as a deterministic, compact JSON line.
func line(v any) ([]byte, error) {
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Writer appends entries to a recording as they happen. It is safe for
// concurrent use, so the taps of both directions can share one.
type Writer struct {
	w   io.Writer
	err error
	mu  sync.Mutex
}

// NewWriter writes h and returns a writer for the entries.
func NewWriter(w io.Writer, h Header) (*Writer, error) {
	h.Format, h.Version = Format, Version
	b, err := line(h)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(b); err != nil {
		return nil, err
	}
	return &Writer{w: w}, nil
}

// Write appends one entry. After a write fails, every later one returns
// the same error.
func (w *Writer) Write(e Entry) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return w.err
	}
	b, err := line(e)
	if err == nil {
		_, err = w.w.Write(b)
	}
	w.err = err
	return err
}

// Err is the first write error, if any.
func (w *Writer) Err() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}

// Encode writes a whole recording.
func Encode(rec *Recording) ([]byte, error) {
	var buf bytes.Buffer
	w, err := NewWriter(&buf, rec.Header)
	if err != nil {
		return nil, err
	}
	for _, e := range rec.Entries {
		if err := w.Write(e); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// FormatError is a file that is not a recording this lspdev reads.
type FormatError struct {
	Err  error
	Line int
}

func (e *FormatError) Error() string { return fmt.Sprintf("recording line %d: %v", e.Line, e.Err) }
func (e *FormatError) Unwrap() error { return e.Err }

// Read reads a whole recording. A header of another format or version
// is refused; so is any line that is not one JSON object.
func Read(r io.Reader) (*Recording, error) {
	br := bufio.NewReader(r)
	rec := &Recording{}
	n := 0
	for {
		raw, err := br.ReadBytes('\n')
		if len(raw) == 0 && errors.Is(err, io.EOF) {
			break
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		n++
		raw = bytes.TrimSuffix(raw, []byte("\n"))
		if jsontext.Value(raw).Kind() != '{' {
			return nil, &FormatError{Line: n, Err: errors.New("not a JSON object")}
		}
		if n == 1 {
			if err := json.Unmarshal(raw, &rec.Header, json.RejectUnknownMembers(true)); err != nil {
				return nil, &FormatError{Line: n, Err: err}
			}
			switch {
			case rec.Header.Format != Format:
				return nil, &FormatError{Line: n, Err: fmt.Errorf("format %q is not %q", rec.Header.Format, Format)}
			case rec.Header.Version != Version:
				return nil, &FormatError{Line: n, Err: fmt.Errorf("version %d is not supported; this lspdev reads %d", rec.Header.Version, Version)}
			}
			continue
		}
		var e Entry
		if err := json.Unmarshal(raw, &e, json.RejectUnknownMembers(true)); err != nil {
			return nil, &FormatError{Line: n, Err: err}
		}
		rec.Entries = append(rec.Entries, e)
	}
	if n == 0 {
		return nil, &FormatError{Line: 1, Err: errors.New("empty file: no header")}
	}
	return rec, nil
}
