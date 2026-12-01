package schema

import (
	json "encoding/json/v2"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

func formal(t *testing.T) *jsonschema.Resolved {
	t.Helper()
	var s jsonschema.Schema
	if err := json.Unmarshal(FormalJSON, &s); err != nil {
		t.Fatal(err)
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func fixtures(t *testing.T, kind string) []string {
	t.Helper()
	var out []string
	for _, pat := range []string{"*.yaml", "*.json"} {
		m, err := filepath.Glob(filepath.Join("..", "..", "..", "testdata", "scenarios", kind, pat))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, m...)
	}
	if len(out) == 0 {
		t.Fatalf("no %s fixtures", kind)
	}
	slices.Sort(out)
	return out
}

func tree(t *testing.T, path string) (any, error) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return decodeTree(b)
}

// The published schema accepts every valid example, so an editor using it
// never flags a suite lspdev runs.
func TestFormalSchemaValidatesEveryValidExample(t *testing.T) {
	rs := formal(t)
	for _, f := range fixtures(t, "valid") {
		v, err := tree(t, f)
		if err != nil {
			t.Fatal(err)
		}
		if err := rs.Validate(v); err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
		}
	}
}

// It also rejects every invalid fixture that parses: the schema is strict
// about the same things the loader is, if not about everything.
func TestFormalSchemaRejectsInvalidFixtures(t *testing.T) {
	rs := formal(t)
	for _, f := range fixtures(t, "invalid") {
		v, err := tree(t, f)
		if err != nil || v == nil {
			continue
		}
		if rs.Validate(v) == nil {
			t.Errorf("%s: the schema accepts it", filepath.Base(f))
		}
	}
}

// Every object in the schema has exactly the members of its Go type, so
// the two cannot drift apart.
func TestFormalSchemaMatchesTypes(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal(FormalJSON, &doc); err != nil {
		t.Fatal(err)
	}
	defs := doc["$defs"].(map[string]any)
	types := map[string]reflect.Type{
		"target": reflect.TypeFor[Target](), "workspace": reflect.TypeFor[Workspace](), "markers": reflect.TypeFor[Markers](),
		"secret": reflect.TypeFor[Secret](), "defaults": reflect.TypeFor[Defaults](), "conformance": reflect.TypeFor[Conformance](),
		"case": reflect.TypeFor[Case](), "step": reflect.TypeFor[Step](), "capture": reflect.TypeFor[Capture](),
		"expectError": reflect.TypeFor[ExpectError](), "docOp": reflect.TypeFor[DocOp](), "openOp": reflect.TypeFor[OpenOp](),
		"changeOp": reflect.TypeFor[ChangeOp](), "textChange": reflect.TypeFor[TextChange](), "positionOp": reflect.TypeFor[PositionOp](),
		"completionOp": reflect.TypeFor[CompletionOp](), "referencesOp": reflect.TypeFor[ReferencesOp](), "renameOp": reflect.TypeFor[RenameOp](),
		"rangeOp": reflect.TypeFor[RangeOp](), "formattingOp": reflect.TypeFor[FormattingOp](), "codeActionOp": reflect.TypeFor[CodeActionOp](),
		"workspaceSymbolOp": reflect.TypeFor[WorkspaceSymbolOp](), "executeCommandOp": reflect.TypeFor[ExecuteCommandOp](),
		"diagnosticsOp": reflect.TypeFor[DiagnosticsOp](), "rawOp": reflect.TypeFor[RawOp](), "assertion": reflect.TypeFor[Assertion](),
		"textAssert": reflect.TypeFor[TextAssert](), "diagnosticsAssert": reflect.TypeFor[DiagnosticsAssert](),
		"diagnosticExpect": reflect.TypeFor[DiagnosticExpect](), "locationExpect": reflect.TypeFor[LocationExpect](),
		"labelsAssert": reflect.TypeFor[LabelsAssert](), "relatedExpect": reflect.TypeFor[RelatedExpect](),
		"symbolExpect": reflect.TypeFor[SymbolExpect](),
	}
	check := func(name string, schema map[string]any, typ reflect.Type) {
		got := slices.Sorted(maps.Keys(schema["properties"].(map[string]any)))
		want := slices.Sorted(maps.Keys(jsonFields(typ)))
		if !slices.Equal(got, want) {
			t.Errorf("%s: schema has %v, %s has %v", name, got, typ.Name(), want)
		}
	}
	check("(root)", doc, reflect.TypeFor[Suite]())
	for name, typ := range types {
		def, ok := defs[name].(map[string]any)
		if !ok {
			t.Errorf("no $defs/%s", name)
			continue
		}
		check(name, def, typ)
	}
	check("formattingOp/options", defs["formattingOp"].(map[string]any)["properties"].(map[string]any)["options"].(map[string]any), reflect.TypeFor[FormattingOptions]())
	check("codeActionOp/select", defs["codeActionOp"].(map[string]any)["properties"].(map[string]any)["select"].(map[string]any), reflect.TypeFor[ActionSelect]())
	// The one-of lists name every operation and every matcher.
	oneOf := func(def string) []string {
		var names []string
		for _, b := range defs[def].(map[string]any)["oneOf"].([]any) {
			names = append(names, b.(map[string]any)["required"].([]any)[0].(string))
		}
		return names
	}
	if got := oneOf("step"); !slices.Equal(got, OperationNames) {
		t.Errorf("step oneOf %v, operations %v", got, OperationNames)
	}
	if got := oneOf("assertion"); !slices.Equal(got, MatcherNames) {
		t.Errorf("assertion oneOf %v, matchers %v", got, MatcherNames)
	}
	// The reference forms together have exactly the reference types' members.
	union := func(def string) []string {
		set := map[string]bool{}
		for _, b := range defs[def].(map[string]any)["oneOf"].([]any) {
			if props, ok := b.(map[string]any)["properties"].(map[string]any); ok {
				for k := range props {
					set[k] = true
				}
			}
		}
		return slices.Sorted(maps.Keys(set))
	}
	for def, typ := range map[string]reflect.Type{"position": positionType, "range": rangeType} {
		if got, want := union(def), slices.Sorted(maps.Keys(jsonFields(typ))); !slices.Equal(got, want) {
			t.Errorf("%s forms have %v, %s has %v", def, got, typ.Name(), want)
		}
	}
}

// The documentation site serves the schema at its $id, so editors can
// fetch it. That copy must be the embedded one.
func TestPublishedSchemaIsTheEmbeddedOne(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "schemas", "suite.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != string(FormalJSON) {
		t.Fatal("docs/schemas/suite.v1.json differs from internal/scenario/schema/suite.v1.json; copy it over")
	}
	var doc map[string]any
	if err := json.Unmarshal(FormalJSON, &doc); err != nil || doc["$id"] != "https://phillarmonic.github.io/lspdev/schemas/suite.v1.json" {
		t.Fatalf("$id %v: %v", doc["$id"], err)
	}
}
