package snapshot

import (
	"strings"
	"testing"
)

func TestEncodeIsCanonical(t *testing.T) {
	a := &Snapshot{
		Spec: "3.17", Client: "vscode", PositionEncoding: "utf-16",
		Capabilities: map[string]any{
			"completionProvider": map[string]any{"triggerCharacters": []any{".", ":", "."}},
			"semanticTokensProvider": map[string]any{"legend": map[string]any{
				"tokenTypes": []any{"variable", "keyword"},
			}},
		},
		Registrations: []Registration{{Method: "z/b"}, {Method: "a/b", Options: map[string]any{"watchers": []any{"b", "a"}}}},
	}
	b := &Snapshot{
		Spec: "3.17", Client: "vscode", PositionEncoding: "utf-16",
		Capabilities: map[string]any{
			"semanticTokensProvider": map[string]any{"legend": map[string]any{
				"tokenTypes": []any{"variable", "keyword"},
			}},
			"completionProvider": map[string]any{"triggerCharacters": []any{":", "."}},
		},
		Registrations: []Registration{{Method: "a/b", Options: map[string]any{"watchers": []any{"a", "b"}}}, {Method: "z/b"}},
	}
	ea, err := Encode(a)
	if err != nil {
		t.Fatal(err)
	}
	eb, err := Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	if string(ea) != string(eb) {
		t.Fatalf("equivalent snapshots encode differently:\n%s\n%s", ea, eb)
	}
	// The legend keeps its order; the trigger characters are a set.
	if !strings.Contains(string(ea), "\"variable\",\n") || !strings.Contains(string(ea), "\".\",\n") {
		t.Fatalf("encoding:\n%s", ea)
	}
	back, err := Decode(ea)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Encode(back)
	if err != nil || string(again) != string(ea) {
		t.Fatalf("round trip changed the bytes: %v\n%s", err, again)
	}
}

func TestDecodeRejectsOtherSchemas(t *testing.T) {
	for doc, want := range map[string]string{
		`{"schema_version":2}`: "schema_version 2 is not supported",
		`{"spec":"3.17"}`:      "schema_version is missing",
		`[1]`:                  "not a snapshot",
		`{"schema_version":1,"incomplete":true,"incomplete_reasons":[]}`: "disagree",
	} {
		if _, err := Decode([]byte(doc)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", doc, err)
		}
	}
}
