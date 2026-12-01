package record2scenario

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/scenario/suitefile"
	"github.com/phillarmonic/lspdev/internal/trace"
)

// markerCandidates are delimiter pairs tried in order; the first whose
// opening never appears in a fixture keeps the fixtures byte for byte.
var markerCandidates = [][2]string{{"{", "}"}, {"<<", ">>"}, {"⟦", "⟧"}, {"⟪lspdev:", "⟫"}}

func (c *converter) suite(rec *trace.Recording, opts Options, steps []any) ([]byte, error) {
	name := opts.Name
	if name == "" {
		name = "recording " + rec.Header.RunID
	}
	var target suitefile.Map
	switch {
	case opts.Profile != "":
		target = suitefile.Map{{K: "profile", V: opts.Profile}}
	case opts.TCP != "":
		target = suitefile.Map{{K: "tcp", V: opts.TCP}}
	case len(opts.Command) > 0:
		target = suitefile.Map{{K: "command", V: suitefile.Flow(opts.Command)}}
	case len(rec.Header.Server) > 0:
		target = suitefile.Map{{K: "command", V: suitefile.Flow(rec.Header.Server)}}
	default:
		return nil, errors.New("the recording does not name its server; give one")
	}
	doc := suitefile.Map{
		{K: "schema_version", V: 1},
		{K: "name", V: name},
		{K: "description", V: fmt.Sprintf("Converted from recording %s by lspdev record convert.", rec.Header.RunID)},
		{K: "target", V: target},
		{K: "spec", V: first(opts.Spec, rec.Header.Spec, "3.17")},
		{K: "client_profiles", V: suitefile.Flow{first(opts.Client, rec.Header.Client, "vscode")}},
	}
	if len(c.texts) > 0 {
		doc = append(doc, suitefile.KV{K: "workspace", V: suitefile.Map{{K: "dir", V: WorkspaceDir}}})
		m, err := c.markers()
		if err != nil {
			return nil, err
		}
		if m != nil {
			doc = append(doc, suitefile.KV{K: "markers", V: m})
		}
	}
	doc = append(doc, suitefile.KV{K: "cases", V: []any{suitefile.Map{{K: "name", V: "recorded session"}, {K: "steps", V: steps}}}})
	return suitefile.Encode(doc)
}

// markers picks delimiters no fixture contains, so the runner finds no
// marker in them and strips nothing. The defaults need no key.
func (c *converter) markers() (suitefile.Map, error) {
	for i, m := range markerCandidates {
		if !slices.ContainsFunc(c.texts, func(t string) bool { return strings.Contains(t, m[0]) }) {
			if i == 0 {
				return nil, nil
			}
			return suitefile.Map{{K: "open", V: m[0]}, {K: "close", V: m[1]}}, nil
		}
	}
	return nil, errors.New("every marker delimiter lspdev tries appears in a recorded document")
}

func first(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// ErrExists is Write's error when the directory already holds a suite.
var ErrExists = errors.New("already exists")

// Write puts the suite and its fixtures under dir. It refuses to replace
// an existing suite, so a conversion never overwrites edited work.
func (r *Result) Write(dir string) error {
	suite := filepath.Join(dir, SuiteFile)
	if _, err := os.Stat(suite); err == nil {
		return fmt.Errorf("%s: %w", suite, ErrExists)
	}
	for _, rel := range slices.Sorted(func(yield func(string) bool) {
		for k := range r.Files {
			if !yield(k) {
				return
			}
		}
	}) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(p, r.Files[rel], 0o600); err != nil {
			return err
		}
	}
	return nil
}
