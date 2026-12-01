package snapshot

import (
	"bytes"
	json "encoding/json/v2"
	"slices"
	"strings"
)

// setKeys name the arrays whose order carries no meaning, wherever they
// appear in capabilities or registration options. They are sorted, so a
// server that lists the same trigger characters in another order makes
// the same snapshot. Every other array keeps its order: a semantic token
// legend's order is the meaning of each index.
var setKeys = map[string]bool{
	"allCommitCharacters":  true,
	"codeActionKinds":      true,
	"commands":             true,
	"documentSelector":     true,
	"filters":              true,
	"moreTriggerCharacter": true,
	"retriggerCharacters":  true,
	"triggerCharacters":    true,
	"watchers":             true,
}

// IsSet reports whether an array under key is a set.
func IsSet(key string) bool { return setKeys[key] }

// Canonical returns a decoded JSON value with every set array sorted by
// its elements' deterministic encoding and duplicates removed.
func Canonical(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			e = Canonical(e)
			if list, ok := e.([]any); ok && setKeys[k] {
				e = sortSet(list)
			}
			out[k] = e
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = Canonical(e)
		}
		return out
	}
	return v
}

func sortSet(list []any) []any {
	type keyed struct {
		v   any
		key string
	}
	ks := make([]keyed, 0, len(list))
	for _, e := range list {
		ks = append(ks, keyed{e, Key(e)})
	}
	slices.SortFunc(ks, func(a, b keyed) int { return strings.Compare(a.key, b.key) })
	ks = slices.CompactFunc(ks, func(a, b keyed) bool { return a.key == b.key })
	out := make([]any, len(ks))
	for i, k := range ks {
		out[i] = k.v
	}
	return out
}

// Key is a value's deterministic JSON encoding, for sorting and
// comparing.
func Key(v any) string {
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return ""
	}
	return string(bytes.TrimSpace(b))
}

// sortRegistrations orders registrations by method, then options.
func sortRegistrations(rs []Registration) {
	slices.SortFunc(rs, func(a, b Registration) int {
		if c := strings.Compare(a.Method, b.Method); c != 0 {
			return c
		}
		return strings.Compare(Key(a.Options), Key(b.Options))
	})
}
