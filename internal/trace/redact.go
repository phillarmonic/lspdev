package trace

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Redaction records one string Redact masked: where it was in the
// message, and a hash of the original, so equal texts stay recognisably
// equal.
type Redaction struct {
	// Path is a JSON pointer into the message.
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// TextKeys are the members whose string values Redact masks: document
// text, edits, and the text features answer with. Every other string,
// such as a URI, a method, or a diagnostic code, is kept.
var TextKeys = []string{"contents", "detail", "documentation", "insertText", "label", "newText", "text", "value"}

// Redact returns a copy of rec whose text is masked. Each masked
// character becomes a placeholder of the same width in UTF-8, UTF-16,
// and UTF-32, and line breaks, spaces, and tabs are kept, so every line
// keeps its length in every position encoding and every range in the
// recording still points at the same place in the rebuilt documents.
func Redact(rec *Recording) (*Recording, error) {
	keys := textKeys()
	out := &Recording{Header: rec.Header, Entries: make([]Entry, len(rec.Entries))}
	out.Header.Redacted = true
	for i, e := range rec.Entries {
		r, err := redactEntry(e, keys)
		if err != nil {
			return nil, fmt.Errorf("entry %d: %w", e.Seq, err)
		}
		out.Entries[i] = r
	}
	return out, nil
}

// RedactEntry masks one entry the way Redact masks a whole recording,
// for a recorder that redacts as it writes. Its header must then set
// Redacted.
func RedactEntry(e Entry) (Entry, error) {
	return redactEntry(e, textKeys())
}

func textKeys() map[string]bool {
	keys := map[string]bool{}
	for _, k := range TextKeys {
		keys[k] = true
	}
	return keys
}

func redactEntry(e Entry, keys map[string]bool) (Entry, error) {
	e.Redactions = slices.Clone(e.Redactions)
	if len(e.Message) > 0 {
		var buf bytes.Buffer
		dec := jsontext.NewDecoder(bytes.NewReader(e.Message))
		enc := jsontext.NewEncoder(&buf)
		if err := rewrite(dec, enc, "", "", keys, &e.Redactions); err != nil {
			return e, err
		}
		e.Message = jsontext.Value(bytes.TrimSuffix(buf.Bytes(), []byte("\n")))
	}
	if len(e.Raw) > 0 {
		e.Raw = redactFrame(e.Raw, e.Message)
	}
	return e, nil
}

// rewrite copies one JSON value from dec to enc, masking the strings of
// the members keys names. key is the member the value sits under; array
// elements inherit it.
func rewrite(dec *jsontext.Decoder, enc *jsontext.Encoder, path, key string, keys map[string]bool, red *[]Redaction) error {
	tok, err := dec.ReadToken()
	if err != nil {
		return err
	}
	switch tok.Kind() {
	case '{':
		if err = enc.WriteToken(tok); err != nil {
			return err
		}
		for dec.PeekKind() != '}' {
			name, nerr := dec.ReadToken()
			if nerr != nil {
				return nerr
			}
			if err = enc.WriteToken(name); err != nil {
				return err
			}
			if err = rewrite(dec, enc, path+"/"+escape(name.String()), name.String(), keys, red); err != nil {
				return err
			}
		}
	case '[':
		if err = enc.WriteToken(tok); err != nil {
			return err
		}
		for i := 0; dec.PeekKind() != ']'; i++ {
			if err = rewrite(dec, enc, path+"/"+strconv.Itoa(i), key, keys, red); err != nil {
				return err
			}
		}
	case '"':
		if s := tok.String(); keys[key] && s != "" {
			*red = append(*red, Redaction{Path: path, SHA256: hash(s)})
			return enc.WriteToken(jsontext.String(Mask(s)))
		}
		return enc.WriteToken(tok)
	default:
		return enc.WriteToken(tok)
	}
	end, err := dec.ReadToken()
	if err != nil {
		return err
	}
	return enc.WriteToken(end)
}

// Mask replaces every character but line breaks, spaces, and tabs with a
// placeholder of the same UTF-8 length, which also has the same UTF-16
// and UTF-32 length.
func Mask(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\n', '\r', '\t', ' ':
			b.WriteRune(r)
		default:
			b.WriteRune(placeholders[utf8.RuneLen(r)])
		}
	}
	return b.String()
}

// placeholders by UTF-8 length. A rune of 1 to 3 bytes is one UTF-16
// unit, and one of 4 bytes is two, so matching the UTF-8 length matches
// all three encodings. RuneLen of an invalid rune is -1; the decoder
// already turned those into U+FFFD, which is 3 bytes.
var placeholders = map[int]rune{1: 'x', 2: 'ß', 3: '•', 4: '𝑥', -1: '•'}

func hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func escape(s string) string { return strings.NewReplacer("~", "~0", "/", "~1").Replace(s) }

// redactFrame rebuilds a raw frame around the redacted body, with its
// Content-Length updated and every other header byte kept, so header
// anomalies survive. A body that never decoded has no structure to
// redact by, so all of it is masked.
func redactFrame(frame []byte, body jsontext.Value) []byte {
	head, rest := splitFrame(frame)
	if len(body) == 0 {
		body = []byte(Mask(string(rest)))
	}
	lines := strings.SplitAfter(string(head), "\n")
	for i, l := range lines {
		name, _, ok := strings.Cut(l, ":")
		if ok && strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			eol := l[len(strings.TrimRight(l, "\r\n")):]
			lines[i] = name + ": " + strconv.Itoa(len(body)) + eol
		}
	}
	return append([]byte(strings.Join(lines, "")), body...)
}

func splitFrame(frame []byte) (head, body []byte) {
	for _, sep := range []string{"\r\n\r\n", "\n\n"} {
		if i := bytes.Index(frame, []byte(sep)); i >= 0 {
			return frame[:i+len(sep)], frame[i+len(sep):]
		}
	}
	return nil, frame
}
