package fixture

import (
	"strings"
	"unicode/utf8"
)

// Delimiters open and close a marker. The defaults are "{" and "}", giving
// {|name}, {[name}, and {name]}. Pick others when the language under test
// uses those shapes itself.
type Delimiters struct {
	Open  string
	Close string
}

// DefaultDelimiters are "{" and "}".
var DefaultDelimiters = Delimiters{Open: "{", Close: "}"}

type markerKind uint8

const (
	markPosition markerKind = iota + 1
	markRangeStart
	markRangeEnd
)

type marker struct {
	name string
	text string
	kind markerKind
	// offset is the byte offset in the clean text.
	offset int
	// line and column locate the marker in the annotated source.
	line, column int
}

func isNameStart(r rune) bool {
	return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

func isNameRune(r rune) bool {
	return isNameStart(r) || r >= '0' && r <= '9' || r == '.' || r == '-'
}

// nameLen returns the byte length of the name at the start of s.
func nameLen(s string) int {
	for i, r := range s {
		if i == 0 && !isNameStart(r) || i > 0 && !isNameRune(r) {
			return i
		}
	}
	return len(s)
}

// scanner strips markers from annotated source.
type scanner struct {
	src     string
	file    string
	d       Delimiters
	clean   strings.Builder
	markers []marker
}

func (s *scanner) errAt(at int, problem Problem, text string) *MarkerError {
	line, col := s.locate(at)
	return &MarkerError{File: s.file, Line: line, Column: col, Marker: text, Problem: problem}
}

// locate turns a source byte offset into a 1-based line and code point
// column.
func (s *scanner) locate(at int) (line, col int) {
	line, start := 1, 0
	for i := range at {
		switch s.src[i] {
		case '\n':
			line, start = line+1, i+1
		case '\r':
			if i+1 < len(s.src) && s.src[i+1] == '\n' {
				continue
			}
			line, start = line+1, i+1
		}
	}
	return line, utf8.RuneCountInString(s.src[start:at]) + 1
}

// scan walks the source once. At each opening delimiter it either reads a
// marker, honours the doubled-delimiter escape, or copies the delimiter as
// ordinary text.
func (s *scanner) scan() error {
	open, closer := s.d.Open, s.d.Close
	i := 0
	for i < len(s.src) {
		j := strings.Index(s.src[i:], open)
		if j < 0 {
			s.clean.WriteString(s.src[i:])
			break
		}
		at := i + j
		s.clean.WriteString(s.src[i:at])
		rest := s.src[at+len(open):]
		// Escape: a doubled opening before marker syntax is that marker's
		// text, literally. "{{|x}" yields "{|x}".
		if after, ok := strings.CutPrefix(rest, open); ok && s.looksLikeMarker(after) {
			s.clean.WriteString(open)
			i = at + 2*len(open)
			continue
		}
		m, n, err := s.parse(at, rest)
		if err != nil {
			return err
		}
		if n == 0 {
			s.clean.WriteString(open)
			i = at + len(open)
			continue
		}
		m.offset = s.clean.Len()
		m.line, m.column = s.locate(at)
		s.markers = append(s.markers, m)
		i = at + len(open) + n + len(closer)
	}
	return nil
}

// looksLikeMarker reports whether s starts with "|", "[", or a name
// followed by "]" and the closing delimiter.
func (s *scanner) looksLikeMarker(rest string) bool {
	if strings.HasPrefix(rest, "|") || strings.HasPrefix(rest, "[") {
		return true
	}
	n := nameLen(rest)
	return n > 0 && strings.HasPrefix(rest[n:], "]"+s.d.Close)
}

// parse reads a marker after an opening delimiter. n is the length of the
// marker body; zero means the text is not a marker at all.
func (s *scanner) parse(at int, rest string) (m marker, n int, err error) {
	closer := s.d.Close
	switch {
	case strings.HasPrefix(rest, "|"), strings.HasPrefix(rest, "["):
		kind := markPosition
		if rest[0] == '[' {
			kind = markRangeStart
		}
		name := nameLen(rest[1:])
		body := 1 + name
		if name == 0 || !strings.HasPrefix(rest[body:], closer) {
			return marker{}, 0, s.errAt(at, Malformed, s.snippet(at))
		}
		return marker{kind: kind, name: rest[1:body], text: s.d.Open + rest[:body] + closer}, body, nil
	default:
		name := nameLen(rest)
		if name > 0 && strings.HasPrefix(rest[name:], "]"+closer) {
			return marker{kind: markRangeEnd, name: rest[:name], text: s.d.Open + rest[:name+1] + closer}, name + 1, nil
		}
	}
	return marker{}, 0, nil
}

// snippet shows the source near a malformed marker.
func (s *scanner) snippet(at int) string {
	end := min(len(s.src), at+24)
	if nl := strings.IndexAny(s.src[at:end], "\r\n"); nl >= 0 {
		end = at + nl
	}
	return s.src[at:end]
}
