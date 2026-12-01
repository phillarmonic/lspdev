// Package lspenum maps the names of LSP enumeration values, such as the
// Function CompletionItemKind or the Deprecated DiagnosticTag, to their
// wire values and back. The names and values come from the LSP 3.18
// metaModel, which includes every 3.17 value, so a scenario can write
// kind: function instead of kind: 3.
package lspenum

import (
	"fmt"
	"strings"
	"sync"

	"github.com/phillarmonic/lspdev/internal/metamodel"
)

type entry struct {
	value any
	name  string
}

var enums = sync.OnceValues(func() (map[string][]entry, error) {
	m, err := metamodel.Load("3.18")
	if err != nil {
		return nil, err
	}
	out := map[string][]entry{}
	for _, e := range m.Enumerations {
		for _, v := range e.Values {
			out[e.Name] = append(out[e.Name], entry{name: v.Name, value: v.Value})
		}
	}
	return out, nil
})

func lookup(enum string) []entry {
	m, err := enums()
	if err != nil {
		panic(fmt.Sprintf("lspenum: the embedded metaModel does not load: %v", err))
	}
	return m[enum]
}

// Value returns the wire value of the named entry of enum, matching the
// name without regard to case. Numbers come back as float64, as JSON
// decodes them.
func Value(enum, name string) (any, bool) {
	for _, e := range lookup(enum) {
		if strings.EqualFold(e.name, name) {
			if n, ok := e.value.(int64); ok {
				return float64(n), true
			}
			return e.value, true
		}
	}
	return nil, false
}

// Name returns the entry name of a wire value, lowercased as scenarios
// write it, or the value itself printed when enum has no such entry.
func Name(enum string, value any) string {
	for _, e := range lookup(enum) {
		if fmt.Sprint(e.value) == fmt.Sprint(value) {
			return strings.ToLower(e.name)
		}
	}
	return fmt.Sprint(value)
}

// Names returns the entry names of enum, lowercased.
func Names(enum string) []string {
	var out []string
	for _, e := range lookup(enum) {
		out = append(out, strings.ToLower(e.name))
	}
	return out
}
