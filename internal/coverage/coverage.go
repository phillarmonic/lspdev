// Package coverage joins the conformance rules with the specification's
// requirement catalog: for each LSP version, which normative sentences a
// rule enforces and which none does yet. A committed baseline of covered
// requirements keeps coverage from silently dropping.
package coverage

import (
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/spec"
)

// Levels group keywords the way severities do.
const (
	LevelMust   = "MUST"
	LevelShould = "SHOULD"
	LevelMay    = "MAY"
)

// Levels lists the levels, strongest first.
var Levels = []string{LevelMust, LevelShould, LevelMay}

// LevelOf folds a keyword and its negation into one level.
func LevelOf(k spec.Keyword) string {
	switch k {
	case spec.Must, spec.MustNot:
		return LevelMust
	case spec.Should, spec.ShouldNot:
		return LevelShould
	}
	return LevelMay
}

// Requirement is one catalog requirement and the rules that enforce it.
type Requirement struct {
	ID      string       `json:"id"`
	Keyword spec.Keyword `json:"keyword"`
	Level   string       `json:"level"`
	Section string       `json:"section"`
	Text    string       `json:"text"`
	// Rules are the rule IDs citing it; empty means uncovered.
	Rules []string `json:"rules"`
}

// Tally counts one level's requirements.
type Tally struct {
	Level   string `json:"level"`
	Total   int    `json:"total"`
	Covered int    `json:"covered"`
}

// Version is the coverage of one LSP version.
type Version struct {
	Version      string        `json:"version"`
	Tallies      []Tally       `json:"tallies"`
	Requirements []Requirement `json:"requirements"`
}

// Report is the coverage of every version.
type Report struct {
	Versions []Version `json:"versions"`
}

// Compute joins rules with the catalog of each version. Only rules that
// apply to a version count for it.
func Compute(rules []engine.Meta, versions []string) (*Report, error) {
	r := &Report{Versions: []Version{}}
	for _, v := range versions {
		cat, err := spec.Load(v)
		if err != nil {
			return nil, err
		}
		citing := map[string][]string{}
		for _, m := range rules {
			if !m.AppliesTo(v) {
				continue
			}
			for _, id := range m.Requirements {
				if strings.HasPrefix(id, v+"/") && !slices.Contains(citing[id], m.ID) {
					citing[id] = append(citing[id], m.ID)
				}
			}
		}
		ver := Version{Version: v, Requirements: make([]Requirement, 0, len(cat.Requirements))}
		tallies := map[string]*Tally{}
		for _, l := range Levels {
			tallies[l] = &Tally{Level: l}
		}
		for _, req := range cat.Requirements {
			rs := citing[req.ID]
			slices.Sort(rs)
			if rs == nil {
				rs = []string{}
			}
			e := Requirement{ID: req.ID, Keyword: req.Keyword, Level: LevelOf(req.Keyword), Section: req.Section, Text: req.Text, Rules: rs}
			ver.Requirements = append(ver.Requirements, e)
			t := tallies[e.Level]
			t.Total++
			if len(rs) > 0 {
				t.Covered++
			}
		}
		for _, l := range Levels {
			ver.Tallies = append(ver.Tallies, *tallies[l])
		}
		r.Versions = append(r.Versions, ver)
	}
	return r, nil
}

// Covered returns the covered requirement IDs of each version, sorted:
// the shape of a baseline.
func (r *Report) Covered() Baseline {
	b := Baseline{}
	for _, v := range r.Versions {
		ids := []string{}
		for _, req := range v.Requirements {
			if len(req.Rules) > 0 {
				ids = append(ids, req.ID)
			}
		}
		b[v.Version] = ids
	}
	return b
}
