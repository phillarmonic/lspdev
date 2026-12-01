package document

import "fmt"

// Encoding is a PositionEncodingKind: the unit a Position's character
// counts.
type Encoding string

// Position encodings. UTF16 is the default every client must support.
const (
	UTF8  Encoding = "utf-8"
	UTF16 Encoding = "utf-16"
	UTF32 Encoding = "utf-32"
)

// Encodings lists every supported encoding.
var Encodings = []Encoding{UTF8, UTF16, UTF32}

// ParseEncoding accepts a negotiated positionEncoding; empty means UTF16.
func ParseEncoding(s string) (Encoding, error) {
	switch e := Encoding(s); e {
	case "":
		return UTF16, nil
	case UTF8, UTF16, UTF32:
		return e, nil
	}
	return "", fmt.Errorf("unknown position encoding %q", s)
}

// units is how many units of e the rune r occupies. size is its UTF-8
// length, which differs from utf8.RuneLen for invalid bytes.
func (e Encoding) units(r rune, size int) int {
	switch e {
	case UTF8:
		return size
	case UTF32:
		return 1
	}
	if r >= 0x10000 {
		return 2
	}
	return 1
}
