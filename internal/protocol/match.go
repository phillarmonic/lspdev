package protocol

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"math"
	"slices"
)

// A Matcher scores how well a raw JSON value fits one variant of an
// or-type: 0 means it cannot be that variant, and a higher score is a
// closer fit. Or-types decode into the best-scoring variant, the first one
// listed on a tie.
type Matcher func(jsontext.Value) int

// Scores a matcher returns.
const (
	NoMatch    = 0
	KindMatch  = 1
	ExactMatch = 2
)

// Best returns the index of the best-scoring matcher, or -1 when none
// matches.
func Best(v jsontext.Value, ms ...Matcher) int {
	best, score := -1, NoMatch
	for i, m := range ms {
		if s := m(v); s > score {
			best, score = i, s
		}
	}
	return best
}

// MatchAny accepts every value; it matches LSPAny.
func MatchAny(jsontext.Value) int { return KindMatch }

// MatchNull matches null.
func MatchNull(v jsontext.Value) int { return kindScore(v, 'n') }

// MatchBool matches true and false.
func MatchBool(v jsontext.Value) int {
	if k := v.Kind(); k == 't' || k == 'f' {
		return KindMatch
	}
	return NoMatch
}

// MatchString matches any string.
func MatchString(v jsontext.Value) int { return kindScore(v, '"') }

// MatchDecimal matches any number.
func MatchDecimal(v jsontext.Value) int { return kindScore(v, '0') }

// MatchInteger matches a number that fits the LSP integer range.
func MatchInteger(v jsontext.Value) int {
	f, ok := number(v)
	if !ok || f != math.Trunc(f) || f < math.MinInt32 || f > math.MaxInt32 {
		return NoMatch
	}
	return KindMatch
}

// MatchUinteger matches a number that fits the LSP uinteger range, 0 to
// 2^31 - 1.
func MatchUinteger(v jsontext.Value) int {
	f, ok := number(v)
	if !ok || f != math.Trunc(f) || f < 0 || f > math.MaxInt32 {
		return NoMatch
	}
	return KindMatch
}

// MatchStringLiteral matches exactly the string lit.
func MatchStringLiteral(v jsontext.Value, lit string) int {
	var s string
	if v.Kind() != '"' || json.Unmarshal(v, &s) != nil || s != lit {
		return NoMatch
	}
	return ExactMatch
}

// MatchEnum matches an enumeration value. kind is the base matcher of the
// enumeration's value type; a known value scores higher than a custom one.
func MatchEnum[T comparable](v jsontext.Value, kind Matcher, known []T) int {
	if kind(v) == NoMatch {
		return NoMatch
	}
	var x T
	if json.Unmarshal(v, &x) == nil && slices.Contains(known, x) {
		return ExactMatch
	}
	return KindMatch
}

// MatchArray matches an array whose every element matches elem. The score
// is the weakest element's; an empty array is a kind match.
func MatchArray(v jsontext.Value, elem Matcher) int {
	if v.Kind() != '[' {
		return NoMatch
	}
	score := ExactMatch
	empty := true
	err := each(v, '[', func(_ string, e jsontext.Value) bool {
		empty = false
		score = min(score, elem(e))
		return score != NoMatch
	})
	if err != nil {
		return NoMatch
	}
	if empty {
		return KindMatch
	}
	return score
}

// MatchTuple matches an array with exactly one element per matcher.
func MatchTuple(v jsontext.Value, items ...Matcher) int {
	if v.Kind() != '[' {
		return NoMatch
	}
	score, i := ExactMatch, 0
	err := each(v, '[', func(_ string, e jsontext.Value) bool {
		if i >= len(items) {
			score = NoMatch
			return false
		}
		score = min(score, items[i](e))
		i++
		return score != NoMatch
	})
	if err != nil || i != len(items) {
		return NoMatch
	}
	return score
}

// MatchMap matches an object whose every member value matches value.
func MatchMap(v jsontext.Value, value Matcher) int {
	if v.Kind() != '{' {
		return NoMatch
	}
	score := ExactMatch
	err := each(v, '{', func(_ string, e jsontext.Value) bool {
		score = min(score, value(e))
		return score != NoMatch
	})
	if err != nil {
		return NoMatch
	}
	return max(score, KindMatch)
}

// MatchOr matches the best of several matchers; it nests an or-type inside
// another.
func MatchOr(v jsontext.Value, ms ...Matcher) int {
	score := NoMatch
	for _, m := range ms {
		score = max(score, m(v))
	}
	return score
}

// Shape is the member layout of a structure, enough to tell structures in
// an or-type apart.
type Shape struct {
	// Literals maps members typed as a string literal to that literal,
	// such as "kind": "create".
	Literals map[string]string
	Required []string
	Optional []string
}

// MatchObject matches an object that has every required member of s and
// whose literal members hold their literals. An object with no members
// outside s is an exact match.
func MatchObject(v jsontext.Value, s *Shape) int {
	if v.Kind() != '{' {
		return NoMatch
	}
	seen := 0
	exact, ok := true, true
	err := each(v, '{', func(name string, e jsontext.Value) bool {
		if lit, isLit := s.Literals[name]; isLit && MatchStringLiteral(e, lit) == NoMatch {
			ok = false
			return false
		}
		switch {
		case slices.Contains(s.Required, name):
			seen++
		case slices.Contains(s.Optional, name):
		default:
			exact = false
		}
		return true
	})
	if err != nil || !ok || seen != len(s.Required) {
		return NoMatch
	}
	if exact {
		return ExactMatch
	}
	return KindMatch
}

func kindScore(v jsontext.Value, k jsontext.Kind) int {
	if v.Kind() == k {
		return KindMatch
	}
	return NoMatch
}

func number(v jsontext.Value) (float64, bool) {
	if v.Kind() != '0' {
		return 0, false
	}
	var f float64
	return f, json.Unmarshal(v, &f) == nil
}

// each calls fn for every element of an array or member of an object until
// fn returns false. Duplicate object members count once each.
func each(v jsontext.Value, open jsontext.Kind, fn func(name string, e jsontext.Value) bool) error {
	dec := jsontext.NewDecoder(bytes.NewReader(v), jsontext.AllowDuplicateNames(true))
	if _, err := dec.ReadToken(); err != nil {
		return err
	}
	for dec.PeekKind() != ']' && dec.PeekKind() != '}' {
		var name string
		if open == '{' {
			tok, err := dec.ReadToken()
			if err != nil {
				return err
			}
			name = tok.String()
		}
		e, err := dec.ReadValue()
		if err != nil {
			return err
		}
		if !fn(name, e) {
			return nil
		}
	}
	return nil
}
