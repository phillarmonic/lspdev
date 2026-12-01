package assert

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// assign matches each want to a distinct have for which ok holds, the
// most it can, and returns for each want the index of its have or -1.
// It is a maximum bipartite matching, so a greedy first pick never steals
// the only have another want could use.
func assign(wants, haves int, ok func(w, h int) bool) []int {
	owner := make([]int, haves)
	for i := range owner {
		owner[i] = -1
	}
	var try func(w int, seen []bool) bool
	try = func(w int, seen []bool) bool {
		for h := range haves {
			if seen[h] || !ok(w, h) {
				continue
			}
			seen[h] = true
			if owner[h] < 0 || try(owner[h], seen) {
				owner[h] = w
				return true
			}
		}
		return false
	}
	for w := range wants {
		try(w, make([]bool, haves))
	}
	got := make([]int, wants)
	for i := range got {
		got[i] = -1
	}
	for h, w := range owner {
		if w >= 0 {
			got[w] = h
		}
	}
	return got
}

// subset reports why actual does not contain expected, or "". Objects
// match when every expected member matches; arrays when every expected
// element matches a distinct actual element, in any order; anything else
// when equal.
func subset(expected, actual any, at string) string {
	switch e := expected.(type) {
	case map[string]any:
		a, ok := actual.(map[string]any)
		if !ok {
			return fmt.Sprintf("%s: expected an object, got %s", at, compact(actual))
		}
		for _, k := range slices.Sorted(maps.Keys(e)) {
			x, ok := a[k]
			if !ok {
				return fmt.Sprintf("%s.%s is missing", at, k)
			}
			if why := subset(e[k], x, at+"."+k); why != "" {
				return why
			}
		}
		return ""
	case []any:
		a, ok := actual.([]any)
		if !ok {
			return fmt.Sprintf("%s: expected an array, got %s", at, compact(actual))
		}
		got := assign(len(e), len(a), func(w, h int) bool { return subset(e[w], a[h], "") == "" })
		for w, h := range got {
			if h < 0 {
				return fmt.Sprintf("%s: no element matches %s", at, compact(e[w]))
			}
		}
		return ""
	}
	if !equalJSON(expected, actual) {
		return fmt.Sprintf("%s: expected %s, got %s", at, compact(expected), compact(actual))
	}
	return ""
}

// contains reports whether hay holds needle: a substring of a string, or
// an element of an array that contains needle as a subset.
func contains(hay, needle any) (bool, error) {
	switch h := hay.(type) {
	case string:
		s, ok := needle.(string)
		if !ok {
			return false, fmt.Errorf("the value is a string, and %s is not", compact(needle))
		}
		return strings.Contains(h, s), nil
	case []any:
		return slices.ContainsFunc(h, func(x any) bool { return subset(needle, x, "") == "" }), nil
	}
	return false, fmt.Errorf("the value is %s, not a string or an array", kindOf(hay))
}

func kindOf(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case map[string]any:
		return "an object"
	case []any:
		return "an array"
	case string:
		return "a string"
	case float64:
		return "a number"
	case bool:
		return "a boolean"
	}
	return fmt.Sprintf("%T", v)
}
