package schema

import (
	"encoding/json/jsontext"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// forbiddenKeys are keys that ask for a shell. A suite is a document, not
// a script, so they are rejected wherever lspdev reads keys, with a reason
// instead of a bare "unknown field".
var forbiddenKeys = map[string]string{
	"shell":      "arbitrary shell execution is not allowed",
	"sh":         "arbitrary shell execution is not allowed",
	"bash":       "arbitrary shell execution is not allowed",
	"zsh":        "arbitrary shell execution is not allowed",
	"fish":       "arbitrary shell execution is not allowed",
	"powershell": "arbitrary shell execution is not allowed",
	"pwsh":       "arbitrary shell execution is not allowed",
	"cmd":        "arbitrary shell execution is not allowed",
	"script":     "arbitrary shell execution is not allowed",
	"exec":       "arbitrary shell execution is not allowed",
	"system":     "arbitrary process strings are not allowed",
	"entrypoint": "arbitrary process strings are not allowed",
	"run":        "run is not a step operation; see the operations in the scenario format reference",
}

// misplacedMatchers are values written under the matcher's own name
// instead of beside it. count is an integer next to path, not a matcher
// object of its own, and the shape is easy to guess wrong.
var misplacedMatchers = map[string]string{
	"count": "count is an integer beside path, as in {path: \"$\", count: 1}",
}

var (
	rawType      = reflect.TypeFor[jsontext.Value]()
	positionType = reflect.TypeFor[PositionRef]()
	rangeType    = reflect.TypeFor[RangeRef]()
	versionsType = reflect.TypeFor[Versions]()
)

// walk checks the decoded document v against the Go type t: every key is
// a known field, every value has the right JSON type, and no key asks for
// a shell. It reports every problem, not just the first, so one load
// lists everything an author has to fix. Values typed jsontext.Value are
// opaque protocol payloads and are not walked.
func walk(path string, v any, t reflect.Type, issues *[]Issue) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	add := func(msg string) { *issues = append(*issues, Issue{Path: path, Message: msg}) }
	switch t {
	case rawType:
		return
	case positionType, rangeType:
		switch v.(type) {
		case string:
			return
		case map[string]any:
		default:
			add("must be a marker name or an object")
			return
		}
	case versionsType:
		switch x := v.(type) {
		case string, float64:
			return
		case []any:
			for i, e := range x {
				switch e.(type) {
				case string, float64:
				default:
					*issues = append(*issues, Issue{Path: index(path, i), Message: "must be a version string such as \"3.17\""})
				}
			}
			return
		}
		add("must be a version string such as \"3.17\", a list of them, or \"all\"")
		return
	}
	if v == nil {
		add("must not be null")
		return
	}
	switch t.Kind() {
	case reflect.Struct:
		walkObject(path, v, t, issues)
	case reflect.Map:
		obj, ok := v.(map[string]any)
		if !ok {
			add("must be an object")
			return
		}
		for _, k := range sortedKeys(obj) {
			walk(joinPointer(path, k), obj[k], t.Elem(), issues)
		}
	case reflect.Slice:
		arr, ok := v.([]any)
		if !ok {
			if path == "/target/command" {
				add("must be an argv array, not a shell string")
				return
			}
			add("must be an array")
			return
		}
		for i, e := range arr {
			walk(index(path, i), e, t.Elem(), issues)
		}
	case reflect.String:
		if _, ok := v.(string); !ok {
			add("must be a string")
		}
	case reflect.Bool:
		if _, ok := v.(bool); !ok {
			add("must be true or false")
		}
	case reflect.Int, reflect.Int64:
		if f, ok := v.(float64); !ok || f != math.Trunc(f) {
			add("must be an integer")
		}
	case reflect.Uint32:
		if f, ok := v.(float64); !ok || f != math.Trunc(f) || f < 0 || f > math.MaxUint32 {
			add("must be a non-negative integer")
		}
	default:
		add("unsupported value")
	}
}

func walkObject(path string, v any, t reflect.Type, issues *[]Issue) {
	obj, ok := v.(map[string]any)
	if !ok {
		p := path
		if p == "" {
			p = "/"
		}
		*issues = append(*issues, Issue{Path: p, Message: "must be an object"})
		return
	}
	fields := jsonFields(t)
	for _, k := range sortedKeys(obj) {
		child := joinPointer(path, k)
		if msg, bad := forbiddenKeys[k]; bad {
			*issues = append(*issues, Issue{Path: child, Message: msg})
			continue
		}
		ft, known := fields[k]
		if !known {
			*issues = append(*issues, Issue{Path: child, Message: "unknown field" + suggest(k, fields)})
			continue
		}
		if msg, misplaced := misplacedMatchers[k]; misplaced {
			if _, isObject := obj[k].(map[string]any); isObject {
				*issues = append(*issues, Issue{Path: child, Message: msg})
				continue
			}
		}
		walk(child, obj[k], ft, issues)
	}
}

// jsonFields maps a struct's JSON member names to their types.
func jsonFields(t reflect.Type) map[string]reflect.Type {
	out := map[string]reflect.Type{}
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" || !f.IsExported() {
			continue
		}
		out[name] = f.Type
	}
	return out
}

// suggest names the known field closest to a misspelt one.
func suggest(k string, fields map[string]reflect.Type) string {
	best, bestD := "", 3
	for name := range fields {
		if d := distance(k, name); d < bestD || d == bestD && best != "" && name < best {
			best, bestD = name, d
		}
	}
	if best == "" {
		return ""
	}
	return "; did you mean " + strconv.Quote(best) + "?"
}

// distance is the Levenshtein distance between two short keys.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

func index(path string, i int) string { return path + "/" + strconv.Itoa(i) }

func joinPointer(base, next string) string {
	next = strings.ReplaceAll(next, "~", "~0")
	return base + "/" + strings.ReplaceAll(next, "/", "~1")
}
