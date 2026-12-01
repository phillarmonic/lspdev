package coverage

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"os"
	"slices"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Baseline is the covered requirement IDs of each version, as committed.
type Baseline map[string][]string

// ReadBaseline loads a baseline file.
func ReadBaseline(path string) (Baseline, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- the user names the baseline file
	if err != nil {
		return nil, errclass.Usage{Err: err, Msg: "read baseline"}
	}
	var base Baseline
	if err := json.Unmarshal(b, &base); err != nil {
		return nil, errclass.Usage{Err: err, Msg: "baseline " + path}
	}
	return base, nil
}

// Write saves the baseline as indented JSON with sorted keys, so it diffs
// well in review.
func (b Baseline) Write(path string) error {
	out, err := json.Marshal(b, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o600)
}

// Comparison is how a report stands against a baseline.
type Comparison struct {
	// Lost are requirements the baseline covers and the rules no longer
	// do: a regression.
	Lost []string `json:"lost"`
	// Gained are requirements covered now but not in the baseline.
	Gained []string `json:"gained"`
}

// Compare checks r against base, for the versions r reports.
func (r *Report) Compare(base Baseline) Comparison {
	c := Comparison{Lost: []string{}, Gained: []string{}}
	now := r.Covered()
	for _, v := range r.Versions {
		was, is := base[v.Version], now[v.Version]
		for _, id := range was {
			if !slices.Contains(is, id) {
				c.Lost = append(c.Lost, id)
			}
		}
		for _, id := range is {
			if !slices.Contains(was, id) {
				c.Gained = append(c.Gained, id)
			}
		}
	}
	return c
}

// Err is an assertion failure when coverage regressed.
func (c Comparison) Err() error {
	if len(c.Lost) == 0 {
		return nil
	}
	return errclass.Assertion{Err: fmt.Errorf("coverage dropped below the baseline: %d requirement(s) no longer covered", len(c.Lost))}
}
