// Package probe plans the requests `lspdev check` sends: which methods a
// server's capabilities advertise, the sample positions in each document
// those methods are asked about, and the follow-up requests a result makes
// possible, such as resolving the first completion item.
//
// Planning is pure: it turns capabilities, documents, and results into
// requests, and leaves sending them to the caller.
package probe

import (
	"math/rand/v2"
	"regexp"
	"slices"

	"github.com/phillarmonic/lspdev/internal/document"
)

// Sample is a position probes ask about, and why it was picked.
type Sample struct {
	// Kind is "marker:<name>", "identifier", "line-start", or "end-of-file".
	Kind string            `json:"kind"`
	Pos  document.Position `json:"position"`
}

// SampleOptions pick the sample positions in one document.
type SampleOptions struct {
	// Markers are the positions a fixture's markers named, by name.
	Markers map[string]document.Position
	// Identifiers is how many identifier starts to sample; zero means 3.
	Identifiers int
	// Seed picks which identifiers. Zero spreads them evenly from the
	// first to the last; any other value picks them pseudo-randomly, the
	// same way for the same seed.
	Seed uint64
}

var identifier = regexp.MustCompile(`[\p{L}_][\p{L}\p{N}_]*`)

// Samples returns the positions to probe in t, counted in enc: every
// marker, a few identifier starts, the start of the first and the middle
// line, and the end of the file. Each position appears once, in that
// order, so a plan is the same on every run.
func Samples(t *document.Text, enc document.Encoding, opts SampleOptions) []Sample {
	var out []Sample
	seen := map[document.Position]bool{}
	add := func(kind string, p document.Position) {
		if !seen[p] {
			seen[p] = true
			out = append(out, Sample{Kind: kind, Pos: p})
		}
	}
	names := make([]string, 0, len(opts.Markers))
	for n := range opts.Markers {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		add("marker:"+n, opts.Markers[n])
	}
	for _, off := range pick(identifierStarts(t.String()), opts.Identifiers, opts.Seed) {
		if p, err := t.Position(off, enc); err == nil {
			add("identifier", p)
		}
	}
	lines := t.LineCount()
	add("line-start", document.Position{})
	add("line-start", document.Position{Line: uint32(lines / 2)}) // #nosec G115 -- a line count is far below 2^32
	if p, err := t.Position(len(t.String()), enc); err == nil {
		add("end-of-file", p)
	}
	return out
}

func identifierStarts(s string) []int {
	locs := identifier.FindAllStringIndex(s, -1)
	out := make([]int, len(locs))
	for i, l := range locs {
		out[i] = l[0]
	}
	return out
}

// pick chooses n of offsets: evenly spread for seed 0, or by a seeded
// shuffle, returned in document order.
func pick(offsets []int, n int, seed uint64) []int {
	if n <= 0 {
		n = 3
	}
	if len(offsets) <= n {
		return offsets
	}
	var chosen []int
	if seed == 0 {
		for i := range n {
			chosen = append(chosen, offsets[i*(len(offsets)-1)/max(n-1, 1)])
		}
		return chosen
	}
	r := rand.New(rand.NewPCG(seed, seed)) // #nosec G404 -- sampling positions, not secrets
	for _, i := range r.Perm(len(offsets))[:n] {
		chosen = append(chosen, offsets[i])
	}
	slices.Sort(chosen)
	return chosen
}
