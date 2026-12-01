package protocol

import (
	json "encoding/json/v2"
	"testing"
)

type holder struct {
	Req Nullable[string] `json:"req"`
	Opt Nullable[string] `json:"opt,omitzero"`
}

func TestNullableStates(t *testing.T) {
	cases := []struct {
		want string
		in   holder
	}{
		{`{"req":null}`, holder{}},
		{`{"req":"a","opt":null}`, holder{Req: Some("a"), Opt: NullOf[string]()}},
		{`{"req":"","opt":""}`, holder{Req: Some(""), Opt: Some("")}},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("marshal %+v = %s, want %s", c.in, b, c.want)
		}
		var back holder
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatal(err)
		}
		again, _ := json.Marshal(back)
		if string(again) != c.want {
			t.Errorf("round trip of %s gave %s", c.want, again)
		}
	}
	var h holder
	if err := json.Unmarshal([]byte(`{"req":"x"}`), &h); err != nil {
		t.Fatal(err)
	}
	if v, ok := h.Req.Get(); !ok || v != "x" {
		t.Errorf("Get = %q, %v", v, ok)
	}
	if !h.Opt.IsZero() || !h.Opt.IsNull() {
		t.Error("absent optional should be zero and null")
	}
}

func TestNullOnlyResult(t *testing.T) {
	b, err := json.Marshal(Null{})
	if err != nil || string(b) != "null" {
		t.Fatalf("%s %v", b, err)
	}
	var n Null
	if err := json.Unmarshal([]byte(`{}`), &n); err == nil {
		t.Error("Null accepted an object")
	}
}
