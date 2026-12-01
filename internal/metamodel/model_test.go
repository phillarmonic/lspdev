package metamodel

import (
	"testing"

	"github.com/phillarmonic/lspdev/internal/metamodel/data"
)

func TestLoadEveryVersion(t *testing.T) {
	for _, v := range data.Versions() {
		m, err := Load(v)
		if err != nil {
			t.Fatalf("%s: %v", v, err)
		}
		if m.MetaData.Version != v+".0" {
			t.Errorf("%s: version %q", v, m.MetaData.Version)
		}
		if len(m.Requests) == 0 || len(m.Notifications) == 0 || len(m.Structures) == 0 ||
			len(m.Enumerations) == 0 || len(m.TypeAliases) == 0 {
			t.Errorf("%s: empty section in %+v", v, m.MetaData)
		}
	}
}

func TestPolymorphicValue(t *testing.T) {
	m, err := Parse([]byte(`{"metaData":{"version":"x"},"requests":[],"notifications":[],"enumerations":[],"typeAliases":[],
	"structures":[{"name":"S","properties":[
		{"name":"m","type":{"kind":"map","key":{"kind":"base","name":"string"},"value":{"kind":"base","name":"integer"}}},
		{"name":"l","type":{"kind":"literal","value":{"properties":[{"name":"a","type":{"kind":"base","name":"string"}}]}}},
		{"name":"s","type":{"kind":"stringLiteral","value":"create"}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	p := m.Structures[0].Properties
	if p[0].Type.MapValue == nil || p[0].Type.MapValue.Name != "integer" {
		t.Errorf("map value: %+v", p[0].Type)
	}
	if p[1].Type.Literal == nil || p[1].Type.Literal.Properties[0].Name != "a" {
		t.Errorf("literal: %+v", p[1].Type)
	}
	if p[2].Type.Value != "create" {
		t.Errorf("string literal: %+v", p[2].Type)
	}
}

func TestUnknownKindFails(t *testing.T) {
	_, err := Parse([]byte(`{"metaData":{"version":"x"},"requests":[],"notifications":[],"enumerations":[],"typeAliases":[],
	"structures":[{"name":"S","properties":[{"name":"x","type":{"kind":"wat"}}]}]}`))
	if err == nil {
		t.Fatal("expected error")
	}
}
