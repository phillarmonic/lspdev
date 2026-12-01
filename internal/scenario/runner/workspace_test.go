package runner_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

func TestWorkspaceDirIsCopiedWithMarkersStripped(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.lab")
	files := map[string]string{
		"suite.yaml": `schema_version: 1
name: dir
target: {command: [lablsp]}
workspace:
  dir: ws
  files:
    src/inline.lab: "let {[b}b{b]} = 2\n"
cases:
  - name: the copy
    steps:
      - diagnostics: {doc: src/main.lab, mode: pull}
        assert:
          - diagnostics: {exact: true}
      - request:
          method: textDocument/definition
          params:
            textDocument: {uri: "${root_uri}/src/main.lab"}
            position: {line: 1, character: 8}
        assert:
          - locations: [{doc: src/main.lab, range: a}]
      - diagnostics: {doc: src/inline.lab}
        assert:
          - diagnostics: {exact: true}
      - change:
          doc: src/main.lab
          edits:
            - {range: {find: "a + 1"}, text: "a + q"}
      - diagnostics: {doc: src/main.lab}
        assert:
          - count: 1
`,
		"ws/src/main.lab":   "let {[a}a{a]} = 1\nlet y = a + 1\n",
		"ws/data/blob.bin":  "\xff\xfe{|not a marker}",
		"ws/src/braces.lab": "let z = 1 # {|unclosed\n",
	}
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "ws", "link.lab")); err != nil {
		t.Fatal(err)
	}
	s, err := schema.LoadFile(filepath.Join(dir, "suite.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	r := run(t, s, runner.Options{Target: lab(t)})
	if err := r.Err(); err != nil {
		t.Fatalf("%v\n%s", err, human(t, r))
	}
}
