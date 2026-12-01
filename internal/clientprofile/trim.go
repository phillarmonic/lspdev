package clientprofile

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"strconv"

	"github.com/phillarmonic/lspdev/internal/metamodel"
)

// trimNamed trims value to the named structure.
func (s *schema) trimNamed(value jsontext.Value, name string, dropped *[]string) (jsontext.Value, error) {
	return s.trim(value, &metamodel.Type{Kind: metamodel.KindReference, Name: name}, "", dropped)
}

// trim removes what t does not define from value: unknown object
// properties, and array elements outside an enumeration that takes no
// custom values. Each removal is recorded in dropped as a JSON Pointer.
// Everything else is left for the shape validator to judge.
func (s *schema) trim(value jsontext.Value, t *metamodel.Type, path string, dropped *[]string) (jsontext.Value, error) {
	switch value.Kind() {
	case '{':
		if props, ok := s.objectBranch(value, t); ok {
			return s.trimObject(value, props, path, dropped)
		}
		if m := s.mapType(t); m != nil {
			return s.trimMap(value, m, path, dropped)
		}
	case '[':
		if elem := s.arrayElement(t); elem != nil {
			return s.trimArray(value, elem, path, dropped)
		}
	}
	return value, nil
}

func (s *schema) trimObject(value jsontext.Value, props []metamodel.Property, path string, dropped *[]string) (jsontext.Value, error) {
	ms, err := members(value)
	if err != nil {
		return nil, err
	}
	kept := ms[:0]
	for _, m := range ms {
		p := findProp(props, m.name)
		if p == nil {
			*dropped = append(*dropped, pointer(path, m.name))
			continue
		}
		if m.value, err = s.trim(m.value, &p.Type, pointer(path, m.name), dropped); err != nil {
			return nil, err
		}
		kept = append(kept, m)
	}
	return encodeObject(kept)
}

func (s *schema) trimMap(value jsontext.Value, valueType *metamodel.Type, path string, dropped *[]string) (jsontext.Value, error) {
	ms, err := members(value)
	if err != nil {
		return nil, err
	}
	for i := range ms {
		if ms[i].value, err = s.trim(ms[i].value, valueType, pointer(path, ms[i].name), dropped); err != nil {
			return nil, err
		}
	}
	return encodeObject(ms)
}

func (s *schema) trimArray(value jsontext.Value, elem *metamodel.Type, path string, dropped *[]string) (jsontext.Value, error) {
	elems, err := elements(value)
	if err != nil {
		return nil, err
	}
	enum := s.closedEnum(elem)
	kept := elems[:0]
	for i, e := range elems {
		p := pointer(path, strconv.Itoa(i))
		if enum != nil && !enumHas(enum, e) {
			*dropped = append(*dropped, p)
			continue
		}
		if e, err = s.trim(e, elem, p, dropped); err != nil {
			return nil, err
		}
		kept = append(kept, e)
	}
	return encodeArray(kept)
}

// objectBranch returns the properties to trim an object against. For an
// or-type it picks the object branch that defines the most of the value's
// members, so an unmatched value is trimmed as little as possible.
func (s *schema) objectBranch(value jsontext.Value, t *metamodel.Type) ([]metamodel.Property, bool) {
	if t.Kind != metamodel.KindOr {
		if t.Kind == metamodel.KindReference {
			if a, ok := s.aliases[t.Name]; ok && !opaque(t.Name) && a.Type.Kind == metamodel.KindOr {
				return s.objectBranch(value, &a.Type)
			}
		}
		return s.objectProps(t)
	}
	ms, err := members(value)
	if err != nil {
		return nil, false
	}
	var best []metamodel.Property
	bestScore, found := -1, false
	for i := range t.Items {
		props, ok := s.objectBranch(value, &t.Items[i])
		if !ok {
			continue
		}
		score := 0
		for _, m := range ms {
			if findProp(props, m.name) != nil {
				score++
			}
		}
		if score > bestScore {
			best, bestScore, found = props, score, true
		}
	}
	return best, found
}

// mapType returns the value type when t is a map, directly or through an
// or-type or alias.
func (s *schema) mapType(t *metamodel.Type) *metamodel.Type {
	switch t.Kind {
	case metamodel.KindMap:
		return t.MapValue
	case metamodel.KindOr:
		for i := range t.Items {
			if m := s.mapType(&t.Items[i]); m != nil {
				return m
			}
		}
	case metamodel.KindReference:
		if a, ok := s.aliases[t.Name]; ok && !opaque(t.Name) {
			return s.mapType(&a.Type)
		}
	}
	return nil
}

// arrayElement returns the element type when t is an array, directly or
// through an or-type or alias.
func (s *schema) arrayElement(t *metamodel.Type) *metamodel.Type {
	switch t.Kind {
	case metamodel.KindArray:
		return t.Element
	case metamodel.KindOr:
		for i := range t.Items {
			if e := s.arrayElement(&t.Items[i]); e != nil {
				return e
			}
		}
	case metamodel.KindReference:
		if a, ok := s.aliases[t.Name]; ok && !opaque(t.Name) {
			return s.arrayElement(&a.Type)
		}
	}
	return nil
}

// closedEnum returns the enumeration t names when it takes no custom
// values.
func (s *schema) closedEnum(t *metamodel.Type) *metamodel.Enumeration {
	if t.Kind != metamodel.KindReference {
		return nil
	}
	if e, ok := s.enums[t.Name]; ok && !e.SupportsCustomValues {
		return e
	}
	return nil
}

func enumHas(e *metamodel.Enumeration, v jsontext.Value) bool {
	var x any
	if json.Unmarshal(v, &x) != nil {
		return false
	}
	for _, entry := range e.Values {
		if entry.Value == x {
			return true
		}
	}
	return false
}

func findProp(props []metamodel.Property, name string) *metamodel.Property {
	for i := range props {
		if props[i].Name == name {
			return &props[i]
		}
	}
	return nil
}
