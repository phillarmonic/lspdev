package lab

import (
	"regexp"
	"strings"
)

// The lab language is small on purpose, just enough to give every LSP
// feature something to answer about:
//
//	let NAME = EXPR   defines NAME; EXPR may reference other names
//	EXPR              any other line is an expression statement
//	# comment         runs to the end of the line
//
// Identifiers are ASCII [A-Za-z_][A-Za-z0-9_]*, numbers are [0-9]+, and
// "let" is the only keyword. Comments and expressions may hold any UTF-8,
// so documents exercise every position encoding. The one diagnostic the
// language knows is a name used but defined nowhere in the document.

// languageID is the languageId the lab server expects in didOpen.
const languageID = "lab"

// diagUndefined is the diagnostic code for an undefined name.
const diagUndefined = "undefined"

type tokenKind int

const (
	tokIdent tokenKind = iota
	tokKeyword
	tokNumber
	tokComment
)

// token is a lexeme with byte offsets into the document.
type token struct {
	text       string
	start, end int
	kind       tokenKind
	decl       bool
}

// definition is a let line. Offsets are bytes into the document.
type definition struct {
	name      string
	expr      string
	nameStart int
	nameEnd   int
	lineStart int
	lineEnd   int
}

// analysis is everything the server knows about one document.
type analysis struct {
	defs      map[string]definition
	tokens    []token
	order     []string
	undefined []token
}

// analyze lexes src line by line and resolves every reference.
func analyze(src string) *analysis {
	a := &analysis{defs: map[string]definition{}}
	for start := 0; start <= len(src); {
		end := strings.IndexByte(src[start:], '\n')
		next := len(src) + 1
		if end < 0 {
			end = len(src)
		} else {
			end += start
			next = end + 1
		}
		lineEnd := end
		if lineEnd > start && src[lineEnd-1] == '\r' {
			lineEnd--
		}
		a.line(src, start, lineEnd)
		start = next
	}
	for _, t := range a.tokens {
		if t.kind == tokIdent && !t.decl {
			if _, ok := a.defs[t.text]; !ok {
				a.undefined = append(a.undefined, t)
			}
		}
	}
	return a
}

// line lexes src[start:end] and records a definition when it is a let line.
func (a *analysis) line(src string, start, end int) {
	first := len(a.tokens)
	for i := start; i < end; {
		c := src[i]
		switch {
		case c == '#':
			a.tokens = append(a.tokens, token{kind: tokComment, start: i, end: end, text: src[i:end]})
			i = end
		case isIdentStart(c):
			j := i + 1
			for j < end && isIdentPart(src[j]) {
				j++
			}
			kind := tokIdent
			if src[i:j] == "let" {
				kind = tokKeyword
			}
			a.tokens = append(a.tokens, token{kind: kind, start: i, end: j, text: src[i:j]})
			i = j
		case c >= '0' && c <= '9':
			j := i + 1
			for j < end && src[j] >= '0' && src[j] <= '9' {
				j++
			}
			a.tokens = append(a.tokens, token{kind: tokNumber, start: i, end: j, text: src[i:j]})
			i = j
		default:
			i++
		}
	}
	toks := a.tokens[first:]
	if len(toks) < 2 || toks[0].kind != tokKeyword || toks[1].kind != tokIdent {
		return
	}
	toks[1].decl = true
	name := toks[1].text
	if _, dup := a.defs[name]; dup {
		return
	}
	expr := ""
	if eq := strings.IndexByte(src[toks[1].end:end], '='); eq >= 0 {
		expr = strings.TrimSpace(stripComment(src[toks[1].end+eq+1 : end]))
	}
	a.defs[name] = definition{
		name: name, expr: expr,
		nameStart: toks[1].start, nameEnd: toks[1].end,
		lineStart: start, lineEnd: end,
	}
	a.order = append(a.order, name)
}

// identAt returns the identifier token touching offset, preferring one that
// starts at or spans it over one that ends at it.
func (a *analysis) identAt(offset int) (token, bool) {
	var touching token
	found := false
	for _, t := range a.tokens {
		if t.kind != tokIdent {
			continue
		}
		if t.start <= offset && offset < t.end {
			return t, true
		}
		if offset == t.end {
			touching, found = t, true
		}
	}
	return touching, found
}

// occurrences lists every identifier token named name, declaration first
// when includeDecl is set.
func (a *analysis) occurrences(name string, includeDecl bool) []token {
	var out []token
	for _, t := range a.tokens {
		if t.kind == tokIdent && t.text == name && (includeDecl || !t.decl) {
			out = append(out, t)
		}
	}
	return out
}

var letLine = regexp.MustCompile(`^\s*let\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*?)\s*$`)

// formatLine is the canonical spelling of one line: trailing blanks
// removed, and a let line written as "let NAME = EXPR".
func formatLine(line string) string {
	if m := letLine.FindStringSubmatch(line); m != nil {
		return "let " + m[1] + " = " + m[2]
	}
	return strings.TrimRight(line, " \t")
}

func stripComment(s string) string {
	before, _, _ := strings.Cut(s, "#")
	return before
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentPart(c byte) bool { return isIdentStart(c) || (c >= '0' && c <= '9') }

// validIdent reports whether s is a whole identifier and not the keyword.
func validIdent(s string) bool {
	if s == "" || s == "let" || !isIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isIdentPart(s[i]) {
			return false
		}
	}
	return true
}
