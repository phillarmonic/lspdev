package metamodel

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
)

// rawType mirrors the JSON form of Type, where "value" changes meaning with
// the kind: a Type for maps, a structure literal for literals, and a scalar
// for string, integer, and boolean literals.
type rawType struct {
	Kind    Kind           `json:"kind"`
	Name    string         `json:"name,omitzero"`
	Element *Type          `json:"element,omitzero"`
	Key     *Type          `json:"key,omitzero"`
	Value   jsontext.Value `json:"value,omitzero"`
	Items   []Type         `json:"items,omitzero"`
}

// UnmarshalJSONFrom decodes a type expression, resolving the polymorphic
// "value" member by kind.
func (t *Type) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var raw rawType
	if err := json.UnmarshalDecode(dec, &raw); err != nil {
		return err
	}
	*t = Type{Kind: raw.Kind, Name: raw.Name, Element: raw.Element, Key: raw.Key, Items: raw.Items}
	switch raw.Kind {
	case KindMap:
		t.MapValue = new(Type)
		return json.Unmarshal(raw.Value, t.MapValue, dec.Options())
	case KindLiteral:
		t.Literal = new(StructureLiteral)
		return json.Unmarshal(raw.Value, t.Literal, dec.Options())
	case KindStringLiteral:
		var s string
		err := json.Unmarshal(raw.Value, &s)
		t.Value = s
		return err
	case KindIntegerLiteral:
		var n int64
		err := json.Unmarshal(raw.Value, &n)
		t.Value = n
		return err
	case KindBooleanLiteral:
		var b bool
		err := json.Unmarshal(raw.Value, &b)
		t.Value = b
		return err
	case KindBase, KindReference, KindArray, KindAnd, KindOr, KindTuple:
		return nil
	}
	return fmt.Errorf("unknown type kind %q", raw.Kind)
}
