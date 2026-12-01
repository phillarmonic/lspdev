package lab

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// A fault makes the lab server break one specification rule on purpose,
// so a conformance rule can be shown to catch it. Each rule family keeps
// its faults in its own faults_<family>.go file and registers them from
// init.
type fault struct {
	name    string
	summary string
}

var registry = map[string]fault{}

// register adds a fault. A duplicate name is a programming error.
func register(name, summary string) string {
	if _, dup := registry[name]; dup {
		panic("lablsp: fault registered twice: " + name)
	}
	registry[name] = fault{name: name, summary: summary}
	return name
}

// faultSet is the faults enabled for one run.
type faultSet map[string]bool

// on reports whether the named fault is enabled.
func (fs faultSet) on(name string) bool { return fs[name] }

// parseFaults turns --fault values into a set, refusing unknown names.
func parseFaults(names []string) (faultSet, error) {
	fs := faultSet{}
	for _, n := range names {
		if _, ok := registry[n]; !ok {
			return nil, fmt.Errorf("unknown fault %q; known faults: %s", n, strings.Join(knownFaults(), ", "))
		}
		fs[n] = true
	}
	return fs, nil
}

func knownFaults() []string {
	return slices.Sorted(maps.Keys(registry))
}

// faultList is a repeatable --fault flag.
type faultList []string

func (f *faultList) String() string { return strings.Join(*f, ",") }

func (f *faultList) Set(v string) error {
	*f = append(*f, v)
	return nil
}
