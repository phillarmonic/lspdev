package config

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
)

type valueKind int

const (
	kindString valueKind = iota
	kindArray
	kindBool
	kindInt
)

type value struct {
	str  string
	arr  []string
	kind valueKind
	n    int
	b    bool
}

func (v value) describe() string {
	switch v.kind {
	case kindArray:
		return "an array"
	case kindBool:
		return "a boolean"
	case kindInt:
		return "an integer"
	}
	return "a string"
}

// splitAssign splits "key = value" and drops a trailing comment.
func splitAssign(line string) (string, value, error) {
	k, rest, ok := strings.Cut(line, "=")
	if !ok {
		return "", value{}, errors.New("expected key = value")
	}
	key := strings.TrimSpace(k)
	if key == "" || strings.ContainsFunc(key, unicode.IsSpace) {
		return "", value{}, errors.New("invalid key " + strconv.Quote(key))
	}
	v, err := parseValue(strings.TrimSpace(rest))
	return key, v, err
}

func parseValue(s string) (value, error) {
	switch {
	case s == "":
		return value{}, errors.New("missing value")
	case s[0] == '"' || s[0] == '\'':
		str, rest, err := readString(s)
		if err != nil {
			return value{}, err
		}
		if err := trailing(rest); err != nil {
			return value{}, err
		}
		return value{kind: kindString, str: str}, nil
	case s[0] == '[':
		arr, err := parseArray(s)
		return value{kind: kindArray, arr: arr}, err
	}
	word, _, _ := strings.Cut(s, "#")
	word = strings.TrimSpace(word)
	switch word {
	case "true", "false":
		return value{kind: kindBool, b: word == "true"}, nil
	}
	if n, err := strconv.Atoi(word); err == nil {
		return value{kind: kindInt, n: n}, nil
	}
	return value{}, errors.New("values are quoted strings, arrays of strings, integers, or booleans")
}

// trailing accepts only whitespace or a comment after a value.
func trailing(rest string) error {
	rest = strings.TrimSpace(rest)
	if rest != "" && rest[0] != '#' {
		return errors.New("unexpected text after value: " + rest)
	}
	return nil
}

func parseArray(s string) ([]string, error) {
	body := strings.TrimSpace(s[1:])
	out := []string{}
	for {
		body = strings.TrimSpace(body)
		switch {
		case body == "":
			return nil, errors.New("unclosed array; arrays must fit on one line")
		case body[0] == ']':
			return out, trailing(body[1:])
		case body[0] != '"' && body[0] != '\'':
			return nil, errors.New("array entries must be quoted strings")
		}
		item, rest, err := readString(body)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
		rest = strings.TrimSpace(rest)
		if strings.HasPrefix(rest, ",") {
			rest = rest[1:]
		} else if !strings.HasPrefix(rest, "]") {
			return nil, errors.New("expected , or ] in array")
		}
		body = rest
	}
}

// readString reads a basic or literal string at the start of s and returns
// the rest of s after the closing quote.
func readString(s string) (string, string, error) {
	if s[0] == '\'' {
		end := strings.IndexByte(s[1:], '\'')
		if end < 0 {
			return "", "", errors.New("unterminated literal string")
		}
		return s[1 : end+1], s[end+2:], nil
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch c := s[i]; c {
		case '"':
			return b.String(), s[i+1:], nil
		case '\\':
			i++
			if i == len(s) {
				return "", "", errors.New("unterminated string")
			}
			switch e := s[i]; e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case '"', '\\':
				b.WriteByte(e)
			default:
				return "", "", errors.New(`unsupported escape \` + string(e))
			}
		default:
			b.WriteByte(c)
		}
	}
	return "", "", errors.New("unterminated string")
}
