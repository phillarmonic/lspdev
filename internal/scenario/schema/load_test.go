package schema

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

func TestValidExamplesLoad(t *testing.T) {
	for _, f := range fixtures(t, "valid") {
		if _, err := LoadFile(f); err != nil {
			t.Errorf("%v", err)
		}
	}
}

func TestLoadKeepsWhatItRead(t *testing.T) {
	s, err := LoadFile(filepath.Join("..", "..", "..", "testdata", "scenarios", "valid", "lab.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.Spec, Versions{"3.17", "3.18"}) {
		t.Errorf("spec %v: an unquoted YAML 3.17 must read as the version", s.Spec)
	}
	if s.Secrets["token"].FromEnv != "LAB_TOKEN" || s.Target.Env["LAB_TOKEN"] != "${secrets.token}" {
		t.Errorf("secrets %+v env %+v", s.Secrets, s.Target.Env)
	}
	if !strings.HasSuffix(filepath.ToSlash(s.Dir), "testdata/scenarios/valid") {
		t.Errorf("dir %q", s.Dir)
	}
	hover := s.Cases[0].Steps[1]
	if name, op := hover.Operation(); name != "hover" || op.(*PositionOp).At.Marker != "x_use" {
		t.Errorf("step 1: %s %+v", name, op)
	}
	if got := s.Cases[0].Steps[2].Hover.At; got.Line == nil || *got.Line != 0 || *got.Character != 4 || got.Encoding != "utf-16" {
		t.Errorf("explicit position %+v", got)
	}
	nav := s.Cases[1].Steps
	if a := nav[0].Definition.At; a.Find != "x +" {
		t.Errorf("anchor %+v", a)
	}
	if l := nav[0].Assert[0].Locations[0]; l.Range.Marker != "def" {
		t.Errorf("location %+v", l)
	}
	raw := s.Cases[3].Steps
	if raw[2].Hover == nil || string(raw[2].Assert[0].Equals) != "null" {
		t.Errorf("equals: null must survive the load: %q", raw[2].Assert[0].Equals)
	}
	if raw[6].ExpectError == nil || *raw[6].ExpectError.Code != -32601 {
		t.Errorf("expect_error %+v", raw[6].ExpectError)
	}
	if s.Cases[4].Skip == "" {
		t.Error("skip reason lost")
	}
}

func TestLoadFromBytesSkipsTheDirectory(t *testing.T) {
	// Without a suite file there is no directory to read, so documents
	// that could be in workspace.dir are accepted.
	_, err := Load([]byte(`{"schema_version": 1, "name": "x", "target": {"profile": "lab"}, "workspace": {"dir": "w"},
		"cases": [{"name": "c", "steps": [{"hover": {"doc": "main.lab", "at": "anything"}}]}]}`), "inline.json")
	if err != nil {
		t.Fatal(err)
	}
}

// A snapshot written beside the suites is a server's interface, not a
// suite, and says so instead of listing every unknown field.
func TestSnapshotIsNotASuite(t *testing.T) {
	snapshot := []byte("{\"schema_version\": 1, \"capabilities\": {}, \"client\": \"vscode\", \"spec\": \"3.17\"}")
	if !IsSnapshot(snapshot) {
		t.Fatal("a snapshot document was not recognised")
	}
	_, err := Load(snapshot, "baseline.json")
	if err == nil || !strings.Contains(err.Error(), "server snapshot") {
		t.Fatalf("%v", err)
	}
	suite := []byte("{\"schema_version\": 1, \"name\": \"x\", \"target\": {\"profile\": \"lab\"}, \"cases\": []}")
	if IsSnapshot(suite) {
		t.Fatal("a suite was read as a snapshot")
	}
}

// target.cwd is expanded like the rest of the target, so a suite can name
// the case's workspace instead of counting parent directories.
func TestTargetCwdTakesReferences(t *testing.T) {
	src := func(cwd string) []byte {
		return []byte("{\"schema_version\": 1, \"name\": \"x\"," +
			" \"target\": {\"command\": [\"s\"], \"cwd\": \"" + cwd + "\"}," +
			" \"workspace\": {\"files\": {\"a.lab\": \"x\"}}," +
			" \"cases\": [{\"name\": \"c\", \"steps\": [{\"hover\": {\"doc\": \"a.lab\", \"at\": {\"line\": 0, \"character\": 0}}}]}]}")
	}
	if _, err := Load(src("${root_path}"), "cwd.json"); err != nil {
		t.Fatal(err)
	}
	_, err := Load(src("${nope}"), "cwd.json")
	if err == nil || !strings.Contains(err.Error(), "/target/cwd: ${nope} is not a variable") {
		t.Fatalf("%v", err)
	}
}

func TestReferencesHonourTheEscape(t *testing.T) {
	got := References("${a} $${b} ${secrets.c}${d}")
	if !slices.Equal(got, []string{"a", "secrets.c", "d"}) {
		t.Fatal(got)
	}
}

// Every invalid fixture fails at load with the usage class, and one error
// lists every problem in it. A new fixture must be added here.
func TestInvalidFixtures(t *testing.T) {
	want := map[string][]string{
		"array.json":         {"array.json: must be an object"},
		"duplicate-key.json": {"duplicate object member name"},
		"duplicate-key.yaml": {`mapping key "name" already defined`},
		"empty.yaml":         {"document is empty"},
		"malformed.yaml":     {"parse: yaml"},
		"missing-dir.yaml":   {"/cases: at least one case", "/workspace/dir: no-such-dir is not a directory"},
		"shell.yaml": {
			"/cases/0/shell: arbitrary shell", "/cases/0/steps/0/run: run is not a step operation",
			"/target/command: must be an argv array, not a shell string",
		},
		"unknown-fields.yaml": {
			`/cases/0/steps/0/hovr: unknown field; did you mean "hover"?`, `/cases/0/steps/1/assert/0/pth: unknown field; did you mean "path"?`,
			"/cases/0/steps/1/hover/position: unknown field", "/target/argv: unknown field", "/timeout: unknown field",
		},
		"types.yaml": {
			"/cases/0/steps: must be an array", "/cases/1/steps/0/assert/0/count: must be an integer",
			"/cases/1/steps/0/assert/1/exists: must be true or false", "/cases/1/steps/0/hover/at: must be a marker name or an object",
			"/cases/1/steps/1/formatting/options/tab_size: must be an integer", "/name: must be a string",
			"/schema_version: must be an integer", `/spec/1: must be a version string`, "/target/command/1: must be a string",
			"/workspace/files/a.lab: must be a string",
		},
		"target.yaml": {
			"/target: exactly one of profile, command, or tcp", "/target/cwd: only applies to command",
			"/target/env: only applies to command", "/target/tcp: must be host:port",
		},
		"references.yaml": {
			`/cases/0/steps/0/hover/at: a.lab: no marker named "missing"`, `/cases/0/steps/1/hover/at: a.lab: anchor "nowhere"`,
			"/cases/0/steps/2/hover/at: line and character are both required", "/cases/0/steps/3/hover/at: a.lab: position 9:0",
			"/cases/0/steps/4/hover/at: use exactly one of", "/cases/0/steps/5/hover/at/encoding: must be utf-8",
			"/cases/0/steps/6/hover/doc: other.lab is not in the workspace", "/cases/0/steps/8/code_action/range: start and end",
			// After the change step the document has a new text, without {|a}.
			`/cases/0/steps/10/hover/at: a.lab: no marker named "a"`,
			"/workspace/files/..~1escape.lab: must be a relative path", "/workspace/files/bad.lab: bad.lab:1:13: duplicate marker name",
		},
		"steps.yaml": {
			"/cases/0/steps/0: needs exactly one operation", "/cases/0/steps/1: has 2 operations (save, hover)",
			`/cases/0/steps/1/id: duplicate step id "one"`, "/cases/0/steps/2/request/method: shutdown is sent by the runner",
			"/cases/0/steps/3/notify/params: must be an object or an array", "/cases/0/steps/4/code_action/select: required with apply or resolve",
			"/cases/0/steps/5/code_action/select: set at least one", "/cases/0/steps/6/change: exactly one of text or edits",
			`/cases/0/steps/7/completion/at: a.lab: no marker named "a"`, "/cases/0/steps/7/completion/trigger_character: must be one character",
			`/cases/0/steps/8/rename/at: a.lab: no marker named "a"`, "/cases/0/steps/8/rename/new_name: required",
			"/cases/0/steps/9/diagnostics/settle: only applies to pushed", "/cases/0/steps/10/diagnostics/mode: must be push or pull",
			"/cases/0/steps/11/execute_command/command: required", `/cases/1/name: duplicate case name "same"`,
			"/cases/1/steps: at least one step", "/cases/1/timeout: must be a positive duration",
		},
		"assertions.yaml": {
			"/cases/0/steps/0/assert/0: needs exactly one of", "/cases/0/steps/0/assert/1: needs exactly one of",
			"/cases/0/steps/0/assert/2/path: applies to equals", "/cases/0/steps/0/assert/3/path: must be a JSON path",
			"/cases/0/steps/0/assert/4/matches: invalid regular expression", "/cases/0/steps/0/assert/5/count: must not be negative",
			"/cases/0/steps/0/assert/6/subset: must be an object or an array", "/cases/0/steps/0/assert/7/text: needs exactly one of",
			"/cases/0/steps/0/assert/8/labels: set include, exclude", "/cases/0/steps/0/assert/9/files/~1abs.lab: must be a relative path",
			"/cases/0/steps/0/assert/9/files/~1abs.lab: must name a golden file", "/cases/0/steps/0/assert/10/diagnostics: set items, exact",
			"/cases/0/steps/0/assert/11/diagnostics/items/0: set range or at", `/cases/0/steps/0/assert/11/diagnostics/items/0/severity: "fatal" is not a DiagnosticSeverity`,
			`/cases/0/steps/0/assert/11/diagnostics/items/1/range: a.lab: no marker named "nope"`,
			"/cases/0/steps/0/assert/12/locations/0/doc: gone.lab is not in the workspace",
			"/cases/0/steps/0/assert/13/latency: must be a positive duration", "/cases/0/steps/0/assert/14/no_violations: must be true",
			"/cases/0/steps/0/assert/15/schema: must be a JSON Schema object", "/cases/0/steps/0/assert/16/ignore: applies to equals and golden",
			"/cases/0/steps/0/assert/17/ignore/0: must be a JSON path", "/cases/0/steps/0/assert/18/labels/order: name at least two",
			`/cases/0/steps/0/assert/18/labels/kinds/x: "widget" is not a CompletionItemKind`,
			"/cases/0/steps/0/assert/19/symbols/0/name: required", `/cases/0/steps/0/assert/19/symbols/0/kind: "gadget" is not a SymbolKind`,
			`/cases/0/steps/0/assert/19/symbols/0/children/0/range: a.lab: no marker named "nope"`,
			`/cases/0/steps/0/assert/20/diagnostics/items/0/tags/0: "shiny" is not a DiagnosticTag`,
			"/cases/0/steps/0/assert/20/diagnostics/items/0/message_matches: invalid regular expression",
			"/cases/0/steps/0/assert/20/diagnostics/items/0/related/0/doc: gone.lab is not in the workspace",
			"/cases/0/steps/1/assert/0/diagnostics/items/0: a range or position needs a step whose operation names a doc",
		},
		"names.yaml": {
			"/cases/0/steps/0/assert/0/matches: ${later} is not a variable", `/cases/0/steps/0/capture/0/name: "greeting" is already`,
			"/cases/0/steps/0/capture/1/path: must be a JSON path such as $.contents.value: a JSON path starts with $", `/cases/0/steps/0/capture/2/name: "root_uri" is already`,
			"/cases/0/steps/1/capture/0/name: already captured at /cases/0/steps/0/capture/1", `/client_profiles/0: "emacs" is not one of`,
			`/conformance/allow/0: "SEM-002" is not a rule ID`, "/conformance/fail_on: must be error, warning, info, or never",
			"/defaults/settle: must be a positive duration", "/defaults/timeout: must be a positive duration",
			"/markers: set both open and close", "/name: required", "/schema_version: version 2 is newer",
			"/secrets/token/from_env: required", "/settings: must be an object", `/spec/0: "3.16" is not one of`,
			`/spec/2: "3.17" is listed twice`, "/target/command/1: ${secrets.missing} names no secret",
			"/target/command/2: ${nobody} is not a variable", "/variables/1bad: name must be an identifier",
			"/variables/greeting: variables are literal", "/variables/token: is also a secret name",
		},
	}
	for _, f := range fixtures(t, "invalid") {
		name := filepath.Base(f)
		expected, ok := want[name]
		if !ok {
			t.Errorf("%s: no expectation; add it to this test", name)
			continue
		}
		delete(want, name)
		_, err := LoadFile(f)
		if errclass.ExitCode(err) != errclass.ExitUsage {
			t.Errorf("%s: exit %d, want 2: %v", name, errclass.ExitCode(err), err)
			continue
		}
		e, ok := errors.AsType[*Error](err)
		if !ok {
			t.Errorf("%s: %T is not a schema error", name, err)
			continue
		}
		if len(e.Issues) != len(expected) {
			t.Errorf("%s: %d issues, want %d:\n%v", name, len(e.Issues), len(expected), err)
		}
		for _, w := range expected {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: missing %q in\n%v", name, w, err)
			}
		}
	}
	for name := range want {
		t.Errorf("%s: expected but there is no such fixture", name)
	}
}
