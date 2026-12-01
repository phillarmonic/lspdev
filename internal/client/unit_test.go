package client

import (
	"encoding/json/jsontext"
	"testing"
)

func TestLookup(t *testing.T) {
	settings := jsontext.Value(`{"lab":{"strict":true,"deep":{"n":1}},"other":2}`)
	tests := map[string]string{
		"":            string(settings),
		"lab":         `{"strict":true,"deep":{"n":1}}`,
		"lab.deep.n":  `1`,
		"other":       `2`,
		"missing":     `null`,
		"lab.missing": `null`,
		"other.n":     `null`,
	}
	for section, want := range tests {
		if got := string(lookup(settings, section)); got != want {
			t.Errorf("lookup(%q) = %s, want %s", section, got, want)
		}
	}
	if got := string(lookup(nil, "lab")); got != "null" {
		t.Errorf("lookup with no settings = %s", got)
	}
}

func TestRegistry(t *testing.T) {
	r := newRegistry()
	if err := r.add([]Registration{{ID: "a", Method: "m1"}, {ID: "b", Method: "m2"}}); err != nil {
		t.Fatal(err)
	}
	if err := r.add([]Registration{{ID: "c"}, {ID: "a"}}); err == nil {
		t.Fatal("duplicate id accepted")
	}
	if got := r.list(); len(got) != 2 {
		t.Fatalf("a refused batch changed the registry: %+v", got)
	}
	if err := r.remove([]string{"a", "zzz"}); err == nil {
		t.Fatal("unknown id removed")
	}
	if err := r.remove([]string{"a"}); err != nil {
		t.Fatal(err)
	}
	if got := r.list(); len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("after remove: %+v", got)
	}
}

func TestProgressTracker(t *testing.T) {
	p := newProgressTracker()
	if err := p.create("t"); err != nil {
		t.Fatal(err)
	}
	if err := p.create("t"); err == nil {
		t.Fatal("a live token was created twice")
	}
	p.update("t", jsontext.Value(`{"kind":"begin","title":"Work","percentage":0}`))
	p.update("t", jsontext.Value(`{"kind":"report","message":"half","percentage":50}`))
	p.update("t", jsontext.Value(`{"kind":"end"}`))
	got := p.list()[0]
	if !got.Created || !got.Begun || !got.Ended || got.Title != "Work" || got.Message != "half" || got.Percentage != 50 || got.Reports != 3 {
		t.Fatalf("progress = %+v", got)
	}
	if err := p.create("t"); err != nil {
		t.Fatalf("an ended token cannot be reused: %v", err)
	}
}

func TestStateNames(t *testing.T) {
	want := []string{"uninitialized", "initializing", "initialized", "shuttingDown", "exited"}
	for i, w := range want {
		if got := State(i).String(); got != w {
			t.Errorf("State(%d) = %s, want %s", i, got, w)
		}
	}
}
