package protocol

import (
	"encoding/json/jsontext"
	"testing"
)

func TestScalarMatchers(t *testing.T) {
	cases := []struct {
		name string
		m    Matcher
		in   string
		want int
	}{
		{"string", MatchString, `"x"`, KindMatch},
		{"string/number", MatchString, `1`, NoMatch},
		{"integer", MatchInteger, `-3`, KindMatch},
		{"integer/fraction", MatchInteger, `1.5`, NoMatch},
		{"integer/range", MatchInteger, `2147483648`, NoMatch},
		{"uinteger", MatchUinteger, `2147483647`, KindMatch},
		{"uinteger/range", MatchUinteger, `2147483648`, NoMatch},
		{"uinteger/negative", MatchUinteger, `-1`, NoMatch},
		{"decimal", MatchDecimal, `1.5`, KindMatch},
		{"bool", MatchBool, `false`, KindMatch},
		{"null", MatchNull, `null`, KindMatch},
		{"any", MatchAny, `{"a":[1]}`, KindMatch},
	}
	for _, c := range cases {
		if got := c.m(jsontext.Value(c.in)); got != c.want {
			t.Errorf("%s(%s) = %d, want %d", c.name, c.in, got, c.want)
		}
	}
}

func TestMatchObject(t *testing.T) {
	create := &Shape{Required: []string{"kind", "uri"}, Optional: []string{"options"}, Literals: map[string]string{"kind": "create"}}
	cases := []struct {
		in   string
		want int
	}{
		{`{"kind":"create","uri":"u"}`, ExactMatch},
		{`{"kind":"create","uri":"u","extra":1}`, KindMatch},
		{`{"kind":"delete","uri":"u"}`, NoMatch},
		{`{"uri":"u"}`, NoMatch},
		{`[]`, NoMatch},
	}
	for _, c := range cases {
		if got := MatchObject(jsontext.Value(c.in), create); got != c.want {
			t.Errorf("MatchObject(%s) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestCompositeMatchers(t *testing.T) {
	ints := func(v jsontext.Value) int { return MatchArray(v, MatchInteger) }
	if got := ints(jsontext.Value(`[1,2]`)); got != KindMatch {
		t.Errorf("array of ints: %d", got)
	}
	if got := ints(jsontext.Value(`[1,"x"]`)); got != NoMatch {
		t.Errorf("mixed array: %d", got)
	}
	if got := ints(jsontext.Value(`[]`)); got != KindMatch {
		t.Errorf("empty array: %d", got)
	}
	if got := MatchTuple(jsontext.Value(`[1,2]`), MatchUinteger, MatchUinteger); got != KindMatch {
		t.Errorf("tuple: %d", got)
	}
	if got := MatchTuple(jsontext.Value(`[1,2,3]`), MatchUinteger, MatchUinteger); got != NoMatch {
		t.Errorf("long tuple: %d", got)
	}
	if got := MatchMap(jsontext.Value(`{"a":"x"}`), MatchString); got != KindMatch {
		t.Errorf("map: %d", got)
	}
	if got := MatchEnum(jsontext.Value(`2`), MatchUinteger, []uint32{1, 2}); got != ExactMatch {
		t.Errorf("known enum: %d", got)
	}
	if got := MatchEnum(jsontext.Value(`9`), MatchUinteger, []uint32{1, 2}); got != KindMatch {
		t.Errorf("custom enum: %d", got)
	}
	if got := Best(jsontext.Value(`"x"`), MatchBool, MatchString, MatchString); got != 1 {
		t.Errorf("Best ties go to the first: %d", got)
	}
	if got := Best(jsontext.Value(`"x"`), MatchBool); got != -1 {
		t.Errorf("Best with no match: %d", got)
	}
}
