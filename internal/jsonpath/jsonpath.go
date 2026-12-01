// Package jsonpath reads and prunes decoded JSON values with the small
// JSON path dialect scenarios use: $ for the whole value, then .name or
// ['name'] for an object member, [n] for an array element, and .* or [*]
// for every member or element.
package jsonpath

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

type segKind uint8

const (
	segMember segKind = iota + 1
	segIndex
	segAll
)

type seg struct {
	name  string
	index int
	kind  segKind
}

// Path is a parsed JSON path.
type Path struct {
	text string
	segs []seg
}

func (p Path) String() string { return p.text }

// Wild reports whether the path can match more than one value.
func (p Path) Wild() bool {
	return slices.ContainsFunc(p.segs, func(s seg) bool { return s.kind == segAll })
}

// Parse reads a path. The empty string means $.
func Parse(text string) (Path, error) {
	p := Path{text: text}
	if text == "" || text == "$" {
		p.text = "$"
		return p, nil
	}
	if text[0] != '$' {
		return p, errors.New("a JSON path starts with $")
	}
	rest := text[1:]
	for rest != "" {
		var s seg
		var err error
		switch rest[0] {
		case '.':
			s, rest, err = member(rest[1:])
		case '[':
			s, rest, err = bracket(rest[1:])
		default:
			err = fmt.Errorf("expected . or [ at %q", rest)
		}
		if err != nil {
			return p, err
		}
		p.segs = append(p.segs, s)
	}
	return p, nil
}

func member(rest string) (seg, string, error) {
	end := strings.IndexAny(rest, ".[")
	if end < 0 {
		end = len(rest)
	}
	name := rest[:end]
	switch name {
	case "":
		return seg{}, rest, errors.New("empty member name")
	case "*":
		return seg{kind: segAll}, rest[end:], nil
	}
	return seg{kind: segMember, name: name}, rest[end:], nil
}

func bracket(rest string) (seg, string, error) {
	if rest != "" && (rest[0] == '\'' || rest[0] == '"') {
		q := rest[0]
		end := strings.IndexByte(rest[1:], q)
		if end < 0 || len(rest) < end+3 || rest[end+2] != ']' {
			return seg{}, rest, errors.New("unclosed quoted member")
		}
		return seg{kind: segMember, name: rest[1 : end+1]}, rest[end+3:], nil
	}
	inner, after, ok := strings.Cut(rest, "]")
	if !ok {
		return seg{}, rest, errors.New("unclosed [")
	}
	if inner == "*" {
		return seg{kind: segAll}, after, nil
	}
	n, err := strconv.Atoi(inner)
	if err != nil || n < 0 {
		return seg{}, rest, fmt.Errorf("[%s] is not an index", inner)
	}
	return seg{kind: segIndex, index: n}, after, nil
}

// Select returns every value the path matches, in document order. A
// member of an object is visited in sorted key order under a wildcard.
func (p Path) Select(doc any) []any {
	nodes := []any{doc}
	for _, s := range p.segs {
		var next []any
		for _, n := range nodes {
			next = append(next, step(n, s)...)
		}
		nodes = next
	}
	return nodes
}

func step(v any, s seg) []any {
	switch t := v.(type) {
	case map[string]any:
		switch s.kind {
		case segMember:
			if x, ok := t[s.name]; ok {
				return []any{x}
			}
		case segAll:
			out := make([]any, 0, len(t))
			for _, k := range slices.Sorted(maps.Keys(t)) {
				out = append(out, t[k])
			}
			return out
		}
	case []any:
		switch s.kind {
		case segIndex:
			if s.index < len(t) {
				return []any{t[s.index]}
			}
		case segAll:
			return t
		}
	}
	return nil
}

// Remove returns a copy of doc without the values the path matches. The
// root itself cannot be removed; removing it returns doc unchanged.
func (p Path) Remove(doc any) any {
	if len(p.segs) == 0 {
		return doc
	}
	return remove(doc, p.segs)
}

func remove(v any, segs []seg) any {
	s, last := segs[0], len(segs) == 1
	switch t := v.(type) {
	case map[string]any:
		out := maps.Clone(t)
		for k, x := range t {
			if s.kind == segAll || s.kind == segMember && s.name == k {
				if last {
					delete(out, k)
				} else {
					out[k] = remove(x, segs[1:])
				}
			}
		}
		return out
	case []any:
		out := make([]any, 0, len(t))
		for i, x := range t {
			hit := s.kind == segAll || s.kind == segIndex && s.index == i
			switch {
			case hit && last:
			case hit:
				out = append(out, remove(x, segs[1:]))
			default:
				out = append(out, x)
			}
		}
		return out
	}
	return v
}
