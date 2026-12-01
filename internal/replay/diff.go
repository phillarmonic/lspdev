package replay

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// absent stands for a member or element one side does not have, which
// is not the same as a JSON null.
type absent struct{}

type change struct {
	a, b any
	path string
}

// diff lists where two decoded JSON values differ, by JSON pointer.
// Objects compare member by member whatever their order; arrays compare
// element by element, so an inserted element shows as every later one
// changing.
func diff(a, b any) []change {
	var out []change
	walk("", a, b, &out)
	return out
}

func walk(path string, a, b any, out *[]change) {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			break
		}
		keys := slices.Collect(maps.Keys(x))
		for k := range y {
			if _, seen := x[k]; !seen {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		for _, k := range slices.Compact(keys) {
			va, ina := x[k]
			vb, inb := y[k]
			p := path + "/" + escape(k)
			switch {
			case !ina:
				*out = append(*out, change{path: p, a: absent{}, b: vb})
			case !inb:
				*out = append(*out, change{path: p, a: va, b: absent{}})
			default:
				walk(p, va, vb, out)
			}
		}
		return
	case []any:
		y, ok := b.([]any)
		if !ok {
			break
		}
		for i := range max(len(x), len(y)) {
			p := path + "/" + strconv.Itoa(i)
			switch {
			case i >= len(x):
				*out = append(*out, change{path: p, a: absent{}, b: y[i]})
			case i >= len(y):
				*out = append(*out, change{path: p, a: x[i], b: absent{}})
			default:
				walk(p, x[i], y[i], out)
			}
		}
		return
	}
	if !scalarEqual(a, b) {
		*out = append(*out, change{path: path, a: a, b: b})
	}
}

// scalarEqual compares two values that are not both objects or both
// arrays. Only equal scalars are equal.
func scalarEqual(a, b any) bool {
	switch a.(type) {
	case map[string]any, []any:
		return false
	}
	switch b.(type) {
	case map[string]any, []any:
		return false
	}
	return a == b
}

func escape(s string) string { return strings.NewReplacer("~", "~0", "/", "~1").Replace(s) }

func encode(v any) (jsontext.Value, error) {
	b, err := json.Marshal(v, json.Deterministic(true))
	return jsontext.Value(b), err
}

// encodeAbsent encodes a value for a report, leaving an absent one empty
// so it drops out of the JSON.
func encodeAbsent(v any) (jsontext.Value, error) {
	if _, ok := v.(absent); ok {
		return nil, nil
	}
	return encode(v)
}
