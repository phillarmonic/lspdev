package extract

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"io/fs"
	"path"

	"github.com/phillarmonic/lspdev/internal/spec"
)

// Options describe one catalog build.
type Options struct {
	// Version is the spec version directory under _specifications/lsp.
	Version string
	// Source is recorded in the catalog as provenance.
	Source spec.Source
}

// Build extracts every normative sentence of one specification version from
// fsys, which is rooted at the upstream repository.
func Build(fsys fs.FS, opts Options) (*spec.Catalog, error) {
	dir := path.Join("_specifications", "lsp", opts.Version)
	lines, err := expand(fsys, dir, "specification.md")
	if err != nil {
		return nil, fmt.Errorf("read spec %s: %w", opts.Version, err)
	}
	c := &spec.Catalog{Version: opts.Version, Source: opts.Source, Requirements: []spec.Requirement{}}
	counters := map[string]int{}
	for _, b := range splitBlocks(lines, "specification") {
		for _, s := range sentences(b.text) {
			kw, ok := classify(s)
			if !ok {
				continue
			}
			key := b.anchor + "/" + string(kw)
			counters[key]++
			c.Requirements = append(c.Requirements, spec.Requirement{
				ID:       fmt.Sprintf("%s/%s-%03d", opts.Version, key, counters[key]),
				Keyword:  kw,
				Severity: spec.SeverityOf(kw),
				Anchor:   b.anchor,
				Section:  b.section,
				File:     b.file,
				Text:     s,
			})
		}
	}
	if len(c.Requirements) == 0 {
		return nil, fmt.Errorf("spec %s: no requirements found", opts.Version)
	}
	return c, nil
}

// Marshal encodes a catalog deterministically with two-space indentation and
// a trailing newline, so regeneration from the same text is byte-identical.
func Marshal(c *spec.Catalog) ([]byte, error) {
	b, err := json.Marshal(c, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return nil, err
	}
	return append(bytes.TrimRight(b, "\n"), '\n'), nil
}
