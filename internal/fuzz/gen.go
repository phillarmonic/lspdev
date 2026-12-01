package fuzz

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/phillarmonic/lspdev/internal/document"
)

// Doc is a document a session can open: a file name and its first text.
type Doc struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// GenOptions shape the sessions a Generator writes.
type GenOptions struct {
	// Ext is the extension of generated documents, without the dot.
	// Default "txt".
	Ext string
	// Corpus are the documents to open. Empty generates three small ones
	// in a toy language of names, numbers, and operators.
	Corpus []Doc
	// HugeLines is how many lines the huge document has. Default 5000.
	HugeLines int
}

// Generator writes a session one operation at a time. Its only input is
// the seed, so the same seed always gives the same operations.
type Generator struct {
	rng  *rand.Rand
	docs map[string][]rune
	// prev is each document's text before its last change, for requests
	// at stale positions.
	prev   map[string]string
	corpus map[string]string
	names  []string
	open   []string
	huge   string
	opts   GenOptions
}

// NewGenerator starts a session from seed.
func NewGenerator(seed uint64, opts GenOptions) *Generator {
	if opts.Ext == "" {
		opts.Ext = "txt"
	}
	if opts.HugeLines <= 0 {
		opts.HugeLines = 5000
	}
	g := &Generator{
		rng:    rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)), // #nosec G404 -- fuzzing wants a reproducible stream, not secrecy
		docs:   map[string][]rune{},
		prev:   map[string]string{},
		corpus: map[string]string{},
		huge:   "huge." + opts.Ext,
		opts:   opts,
	}
	for _, d := range opts.Corpus {
		g.names = append(g.names, d.Name)
		g.corpus[d.Name] = d.Text
	}
	if len(g.names) == 0 {
		for _, n := range []string{"a", "b", "c"} {
			g.names = append(g.names, n+"."+opts.Ext)
		}
	}
	return g
}

// Generate returns the first n operations of seed's session.
func Generate(seed uint64, n int, opts GenOptions) []Op {
	g := NewGenerator(seed, opts)
	ops := make([]Op, n)
	for i := range ops {
		ops[i] = g.Next()
	}
	return ops
}

// Next writes the next operation.
func (g *Generator) Next() Op {
	if len(g.open) == 0 {
		return g.openOp()
	}
	switch r := g.rng.IntN(100); {
	case r < 35:
		return g.change()
	case r < 60:
		return g.request(false)
	case r < 68:
		return g.request(true)
	case r < 73:
		return g.storm()
	case r < 78:
		return g.stale()
	case r < 84:
		return g.closeOp()
	case r < 99:
		if len(g.open) < len(g.names) {
			return g.openOp()
		}
		return g.change()
	default:
		if !slices.Contains(g.open, g.huge) {
			return g.hugeOp()
		}
		return g.request(false)
	}
}

func (g *Generator) pick() string { return g.open[g.rng.IntN(len(g.open))] }

func (g *Generator) opened(name, text string) Op {
	g.open = append(g.open, name)
	slices.Sort(g.open)
	g.docs[name] = []rune(text)
	delete(g.prev, name)
	return Op{Kind: Open, Doc: name, Text: text}
}

func (g *Generator) openOp() Op {
	var closed []string
	for _, n := range g.names {
		if !slices.Contains(g.open, n) {
			closed = append(closed, n)
		}
	}
	name := closed[g.rng.IntN(len(closed))]
	text, ok := g.corpus[name]
	if !ok {
		text = g.document()
	}
	return g.opened(name, text)
}

func (g *Generator) hugeOp() Op {
	var b strings.Builder
	for i := range g.opts.HugeLines {
		b.WriteString("let v" + strconv.Itoa(i) + " = v" + strconv.Itoa(i/2) + " + " + strconv.Itoa(i) + "\n")
	}
	return g.opened(g.huge, b.String())
}

func (g *Generator) closeOp() Op {
	name := g.pick()
	g.open = slices.DeleteFunc(g.open, func(n string) bool { return n == name })
	delete(g.docs, name)
	return Op{Kind: Close, Doc: name}
}

func (g *Generator) change() Op {
	name := g.pick()
	text := g.docs[name]
	start := g.rng.IntN(len(text) + 1)
	end := start + g.rng.IntN(min(10, len(text)-start)+1)
	insert := g.tokens(g.rng.IntN(4))
	if start == end && insert == "" {
		insert = g.token()
	}
	g.prev[name] = string(text)
	next := slices.Concat(text[:start], []rune(insert), text[end:])
	g.docs[name] = next
	return Op{Kind: Change, Doc: name, Start: start, End: end, Text: insert}
}

func (g *Generator) request(cancel bool) Op {
	name := g.pick()
	return Op{Kind: Request, Doc: name, Method: g.method(), Start: g.rng.IntN(len(g.docs[name]) + 1), Cancel: cancel}
}

func (g *Generator) storm() Op {
	name := g.pick()
	return Op{Kind: Storm, Doc: name, Method: g.method(), Start: g.rng.IntN(len(g.docs[name]) + 1), Count: 4 + g.rng.IntN(13)}
}

// stale asks about a position in the document as it was before its last
// change, which may now be past a line's end or the document's.
func (g *Generator) stale() Op {
	name := g.pick()
	old, ok := g.prev[name]
	if !ok {
		old = string(g.docs[name])
	}
	runes := []rune(old)
	off := len(string(runes[:g.rng.IntN(len(runes)+1)]))
	pos, _ := document.NewText(old).Position(off, document.UTF16)
	if !ok {
		pos.Line += uint32(1 + g.rng.IntN(3)) // #nosec G115 -- a small positive number
	}
	return Op{Kind: Request, Doc: name, Method: g.method(), Stale: true, Line: pos.Line, Character: pos.Character}
}

func (g *Generator) method() string { return Methods[g.rng.IntN(len(Methods))] }

// tokens is the toy language: names, numbers, operators, comments, line
// breaks, and characters that are one, two, three, and four UTF-8 bytes.
var tokens = []string{"let ", "x", "y", "value", " = ", "1", "42", " + ", "\n", " ", "# note", "é", "€", "𝄞", "~", "(", ")", "\t"}

func (g *Generator) token() string { return tokens[g.rng.IntN(len(tokens))] }

func (g *Generator) tokens(n int) string {
	var b strings.Builder
	for range n {
		b.WriteString(g.token())
	}
	return b.String()
}

func (g *Generator) document() string {
	var b strings.Builder
	for range 1 + g.rng.IntN(12) {
		if g.rng.IntN(2) == 0 {
			b.WriteString("let ")
		}
		b.WriteString(g.tokens(1 + g.rng.IntN(5)))
		b.WriteString("\n")
	}
	return b.String()
}
