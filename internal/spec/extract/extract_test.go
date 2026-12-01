package extract

import (
	"bytes"
	"testing"
	"testing/fstest"

	"github.com/phillarmonic/lspdev/internal/spec"
)

func fixture() fstest.MapFS {
	return fstest.MapFS{
		"_specifications/lsp/9.9/specification.md": {Data: []byte(`---
title: must be ignored because it is front matter
---

## <a href="#base" name="base" class="anchor">Base</a>

Intro text without keywords. The client must send a header. Servers should not crash,
and they may log.

{% include_relative general/life.md %}
{% include messages/9.9/exit.md %}
`)},
		"_specifications/lsp/9.9/general/life.md": {Data: []byte(`#### <a href="#shutdown" name="shutdown" class="anchor">Shutdown</a>

- Clients MUST NOT send requests after shutdown.
- This is an optional property, so it is not required.

` + "```typescript" + `
export interface Foo {
	/**
	 * The server SHALL answer. Code is irrelevant.
	 */
	x: number;
}
` + "```" + `

| Field | Description |
| a | The value must be positive. |
`)},
		"_specifications/lsp/9.9/orphan.md": {Data: []byte("# <a name=\"orphan\"></a>Orphan\n\nIt should still be read.\n")},
		"_includes/messages/9.9/exit.md":    {Data: []byte("#### <a name=\"exit\">Exit</a>\n\nThe server should exit with code 0, e.g. on success. Done.\n")},
	}
}

func build(t *testing.T) *spec.Catalog {
	t.Helper()
	c, err := Build(fixture(), Options{Version: "9.9", Source: spec.Source{Commit: "abc"}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBuildExtractsInDocumentOrder(t *testing.T) {
	want := []struct{ id, file, text string }{
		{"9.9/base/MUST-001", "_specifications/lsp/9.9/specification.md", "The client must send a header."},
		{"9.9/base/SHOULD_NOT-001", "_specifications/lsp/9.9/specification.md", "Servers should not crash, and they may log."},
		{"9.9/shutdown/MUST_NOT-001", "_specifications/lsp/9.9/general/life.md", "Clients MUST NOT send requests after shutdown."},
		{"9.9/shutdown/MUST-001", "_specifications/lsp/9.9/general/life.md", "The server SHALL answer."},
		{"9.9/shutdown/MUST-002", "_specifications/lsp/9.9/general/life.md", "a The value must be positive."},
		{"9.9/exit/SHOULD-001", "_includes/messages/9.9/exit.md", "The server should exit with code 0, e.g. on success."},
		{"9.9/orphan/SHOULD-001", "_specifications/lsp/9.9/orphan.md", "It should still be read."},
	}
	got := build(t).Requirements
	if len(got) != len(want) {
		for _, r := range got {
			t.Logf("%s %q", r.ID, r.Text)
		}
		t.Fatalf("got %d requirements, want %d", len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.ID != w.id || g.File != w.file || g.Text != w.text {
			t.Errorf("#%d: got %s %s %q\nwant %s %s %q", i, g.ID, g.File, g.Text, w.id, w.file, w.text)
		}
	}
	if got[0].Section != "Base" || got[0].Severity != spec.SeverityError {
		t.Errorf("section/severity %+v", got[0])
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]spec.Keyword{
		"It must not fail.":              spec.MustNot,
		"It MUST work.":                  spec.Must,
		"A REQUIRED field.":              spec.Must,
		"It should not fail.":            spec.ShouldNot,
		"This is NOT RECOMMENDED.":       spec.ShouldNot,
		"It is RECOMMENDED.":             spec.Should,
		"Servers may log.":               spec.May,
		"An OPTIONAL value.":             spec.May,
		"It must be done and may skip.":  spec.Must,
		"mustard is not a keyword":       "",
		"an optional property":           "",
		"this is required by the client": "",
		"we shall see":                   "",
	}
	for in, want := range cases {
		got, ok := classify(in)
		if got != want || ok != (want != "") {
			t.Errorf("%q: got %q %v, want %q", in, got, ok, want)
		}
	}
}

func TestMarshalIsDeterministic(t *testing.T) {
	a, err := Marshal(build(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Marshal(build(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) || !bytes.HasSuffix(a, []byte("}\n")) {
		t.Fatal("marshal output differs between runs or lacks trailing newline")
	}
}

func TestBuildFailsWithoutRequirements(t *testing.T) {
	fsys := fstest.MapFS{"_specifications/lsp/1.0/specification.md": {Data: []byte("# Nothing normative here.\n")}}
	if _, err := Build(fsys, Options{Version: "1.0"}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := Build(fsys, Options{Version: "2.0"}); err == nil {
		t.Fatal("expected error for missing version")
	}
}

func TestIncludeCycleTerminates(t *testing.T) {
	fsys := fstest.MapFS{
		"_specifications/lsp/1.0/specification.md": {Data: []byte("{% include_relative a.md %}\n")},
		"_specifications/lsp/1.0/a.md":             {Data: []byte("{% include_relative specification.md %}\nIt must stop.\n")},
	}
	c, err := Build(fsys, Options{Version: "1.0"})
	if err != nil || len(c.Requirements) != 1 {
		t.Fatalf("err %v, %d requirements", err, len(c.Requirements))
	}
}
