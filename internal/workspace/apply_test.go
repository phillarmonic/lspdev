package workspace

import (
	json "encoding/json/v2"
	"errors"
	"maps"
	"testing"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

func edit(t *testing.T, raw string) *lsp318.WorkspaceEdit {
	t.Helper()
	var e lsp318.WorkspaceEdit
	if err := json.Unmarshal([]byte(raw), &e); err != nil {
		t.Fatal(err)
	}
	return &e
}

func seed() *Workspace {
	w := New(document.UTF16)
	w.Open("file:///p/main.go", "go", 7, "package main\n\nimport \"fmt\"\n\nfunc main() {}\n")
	w.Put("file:///p/lib/a.go", "package lib\n")
	w.Put("file:///p/lib/b.go", "package lib // b\n")
	return w
}

func TestApplyDocumentChangesInOrder(t *testing.T) {
	w := seed()
	res, err := w.Apply(edit(t, `{
		"documentChanges": [
			{"textDocument": {"uri": "file:///p/main.go", "version": 7}, "edits": [
				{"range": {"start": {"line": 2, "character": 0}, "end": {"line": 3, "character": 0}}, "newText": ""},
				{"range": {"start": {"line": 4, "character": 14}, "end": {"line": 4, "character": 14}}, "newText": " // done", "annotationId": "tidy"}
			]},
			{"kind": "create", "uri": "file:///p/new.go"},
			{"textDocument": {"uri": "file:///p/new.go", "version": null}, "edits": [
				{"range": {"start": {"line": 0, "character": 0}, "end": {"line": 0, "character": 0}}, "newText": "package main\n"}
			]},
			{"kind": "rename", "oldUri": "file:///p/lib", "newUri": "file:///p/pkg"},
			{"kind": "delete", "uri": "file:///p/pkg/b.go"}
		],
		"changeAnnotations": {"tidy": {"label": "Tidy", "needsConfirmation": true}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"file:///p/main.go":  "package main\n\n\nfunc main() {} // done\n",
		"file:///p/new.go":   "package main\n",
		"file:///p/pkg/a.go": "package lib\n",
	}
	if got := w.Snapshot(); !maps.Equal(got, want) {
		t.Errorf("workspace = %q\nwant %q", got, want)
	}
	if v, _ := w.Version("file:///p/main.go"); v != 8 {
		t.Errorf("main.go version %d, want 8", v)
	}
	if !res.NeedsConfirmation || len(res.Annotations) != 1 {
		t.Errorf("result %+v", res)
	}
}

// TestFailuresApplyNothing checks that a failing operation late in the
// list leaves every earlier operation unapplied.
func TestFailuresApplyNothing(t *testing.T) {
	prefix := `{"kind": "create", "uri": "file:///p/x.go"},
		{"textDocument": {"uri": "file:///p/lib/a.go", "version": null}, "edits": [
			{"range": {"start": {"line": 0, "character": 0}, "end": {"line": 0, "character": 7}}, "newText": "PACKAGE"}]},`
	cases := []struct {
		check func(error) bool
		name  string
		op    string
	}{
		{
			name: "stale version", op: `{"textDocument": {"uri": "file:///p/main.go", "version": 6}, "edits": []}`,
			check: func(err error) bool {
				var e *StaleVersionError
				return errors.As(err, &e) && e.Want == 6 && e.Have == 7
			},
		},
		{
			name: "versioned edit to a closed file", op: `{"textDocument": {"uri": "file:///p/lib/b.go", "version": 1}, "edits": []}`,
			check: func(err error) bool { var e *StaleVersionError; return errors.As(err, &e) && !e.Open },
		},
		{
			name: "overlap", op: `{"textDocument": {"uri": "file:///p/main.go", "version": 7}, "edits": [
			{"range": {"start": {"line": 0, "character": 0}, "end": {"line": 0, "character": 7}}, "newText": "a"},
			{"range": {"start": {"line": 0, "character": 3}, "end": {"line": 0, "character": 9}}, "newText": "b"}]}`,
			check: func(err error) bool { var e *document.OverlapError; return errors.As(err, &e) },
		},
		{
			name: "create existing", op: `{"kind": "create", "uri": "file:///p/main.go"}`,
			check: func(err error) bool { var e *FileExistsError; return errors.As(err, &e) },
		},
		{
			name: "rename missing", op: `{"kind": "rename", "oldUri": "file:///p/none.go", "newUri": "file:///p/y.go"}`,
			check: func(err error) bool { var e *FileNotFoundError; return errors.As(err, &e) },
		},
		{
			name: "delete folder without recursive", op: `{"kind": "delete", "uri": "file:///p/lib"}`,
			check: func(err error) bool { var e *DirectoryNotEmptyError; return errors.As(err, &e) },
		},
		{
			name: "unknown annotation", op: `{"kind": "delete", "uri": "file:///p/lib/b.go", "annotationId": "nope"}`,
			check: func(err error) bool { var e *UnknownAnnotationError; return errors.As(err, &e) },
		},
		{
			name: "snippet", op: `{"textDocument": {"uri": "file:///p/main.go", "version": 7}, "edits": [
			{"range": {"start": {"line": 0, "character": 0}, "end": {"line": 0, "character": 0}}, "snippet": {"kind": "snippet", "value": "$0"}}]}`,
			check: func(err error) bool { var e *UnsupportedEditError; return errors.As(err, &e) },
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := seed()
			before := w.Snapshot()
			_, err := w.Apply(edit(t, `{"documentChanges": [`+prefix+c.op+`]}`))
			if !c.check(err) {
				t.Fatalf("got %v", err)
			}
			var oe *OperationError
			if !errors.As(err, &oe) || oe.Index != 2 {
				t.Errorf("error not located at documentChanges[2]: %v", err)
			}
			if !maps.Equal(w.Snapshot(), before) {
				t.Errorf("workspace changed after a failed edit: %q", w.Snapshot())
			}
			if v, _ := w.Version("file:///p/main.go"); v != 7 {
				t.Errorf("version moved to %d", v)
			}
		})
	}
}

func TestFileOperationOptions(t *testing.T) {
	w := seed()
	_, err := w.Apply(edit(t, `{"documentChanges": [
		{"kind": "create", "uri": "file:///p/main.go", "options": {"ignoreIfExists": true}},
		{"kind": "create", "uri": "file:///p/lib/a.go", "options": {"overwrite": true, "ignoreIfExists": true}},
		{"kind": "rename", "oldUri": "file:///p/lib/b.go", "newUri": "file:///p/main.go", "options": {"ignoreIfExists": true}},
		{"kind": "delete", "uri": "file:///p/gone.go", "options": {"ignoreIfNotExists": true}}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := w.Content("file:///p/lib/a.go"); c != "" {
		t.Errorf("overwrite should win over ignoreIfExists: %q", c)
	}
	if c, _ := w.Content("file:///p/main.go"); c == "" {
		t.Error("ignoreIfExists create replaced main.go")
	}
	if _, ok := w.Content("file:///p/lib/b.go"); !ok {
		t.Error("ignored rename moved b.go")
	}
	if _, err := w.Apply(edit(t, `{"documentChanges": [{"kind": "delete", "uri": "file:///p/lib", "options": {"recursive": true}}]}`)); err != nil {
		t.Fatal(err)
	}
	if got := w.Files(); len(got) != 1 || got[0] != "file:///p/main.go" {
		t.Errorf("files after recursive delete: %v", got)
	}
}

func TestChangesMapWhenNoDocumentChanges(t *testing.T) {
	w := seed()
	_, err := w.Apply(edit(t, `{"changes": {
		"file:///p/lib/a.go": [{"range": {"start": {"line": 0, "character": 8}, "end": {"line": 0, "character": 11}}, "newText": "core"}],
		"file:///p/lib/b.go": [{"range": {"start": {"line": 0, "character": 8}, "end": {"line": 0, "character": 11}}, "newText": "core"}]
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, uri := range []string{"file:///p/lib/a.go", "file:///p/lib/b.go"} {
		if c, _ := w.Content(uri); c[:12] != "package core" {
			t.Errorf("%s = %q", uri, c)
		}
	}
	_, err = w.Apply(edit(t, `{"changes": {"file:///p/missing.go": []}}`))
	var nf *FileNotFoundError
	if !errors.As(err, &nf) {
		t.Errorf("missing file: %v", err)
	}
	if !IsConflict(&StaleVersionError{}) || IsConflict(nf) {
		t.Error("IsConflict misclassifies")
	}
}
