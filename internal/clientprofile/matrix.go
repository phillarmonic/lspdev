package clientprofile

import (
	"fmt"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/metamodel/data"
)

// All selects every profile or every spec version in Matrix.
const All = "all"

// Cell is one run of a profile by spec matrix.
type Cell struct {
	Profile string `json:"profile"`
	Spec    string `json:"spec"`
}

func (c Cell) String() string { return c.Profile + "@" + c.Spec }

// Matrix expands profile and spec lists into cells, profile-major and in
// the order given. "all" expands to every profile or every version, an
// empty list means the default, and duplicates collapse.
func Matrix(profiles, specs []string) ([]Cell, error) {
	ps, err := expand(profiles, names, Default, "client profile")
	if err != nil {
		return nil, err
	}
	ss, err := expand(specs, data.Versions(), data.DefaultVersion, "LSP version")
	if err != nil {
		return nil, err
	}
	cells := make([]Cell, 0, len(ps)*len(ss))
	for _, p := range ps {
		for _, s := range ss {
			cells = append(cells, Cell{Profile: p, Spec: s})
		}
	}
	return cells, nil
}

func expand(list, known []string, def, what string) ([]string, error) {
	if len(list) == 0 {
		return []string{def}, nil
	}
	var out []string
	add := func(v string) {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	for _, v := range list {
		switch {
		case v == All:
			for _, k := range known {
				add(k)
			}
		case slices.Contains(known, v):
			add(v)
		default:
			return nil, fmt.Errorf("unknown %s %q (known: %s, or %s)", what, v, strings.Join(known, ", "), All)
		}
	}
	return out, nil
}
