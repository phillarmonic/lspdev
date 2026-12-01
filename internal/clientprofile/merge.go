package clientprofile

import (
	"encoding/json/jsontext"
	"fmt"
)

// Merge applies JSON merge patches (RFC 7396) to base in order. An object
// member in a patch merges into the same member of base, null removes it,
// and any other value replaces it. A patch that is not an object replaces
// the whole value.
func Merge(base jsontext.Value, patches ...jsontext.Value) (jsontext.Value, error) {
	out := base
	for i, p := range patches {
		if !p.IsValid() {
			return nil, fmt.Errorf("override %d is not valid JSON", i+1)
		}
		var err error
		if out, err = mergePatch(out, p); err != nil {
			return nil, fmt.Errorf("override %d: %w", i+1, err)
		}
	}
	return out, nil
}

func mergePatch(target, patch jsontext.Value) (jsontext.Value, error) {
	if patch.Kind() != '{' {
		return patch, nil
	}
	var base []member
	if target.Kind() == '{' {
		var err error
		if base, err = members(target); err != nil {
			return nil, err
		}
	}
	ms, err := members(patch)
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		i := indexOf(base, m.name)
		if m.value.Kind() == 'n' {
			if i >= 0 {
				base = append(base[:i], base[i+1:]...)
			}
			continue
		}
		var current jsontext.Value
		if i >= 0 {
			current = base[i].value
		}
		merged, err := mergePatch(current, m.value)
		if err != nil {
			return nil, err
		}
		if i >= 0 {
			base[i].value = merged
		} else {
			base = append(base, member{name: m.name, value: merged})
		}
	}
	return encodeObject(base)
}

func indexOf(ms []member, name string) int {
	for i := range ms {
		if ms[i].name == name {
			return i
		}
	}
	return -1
}
