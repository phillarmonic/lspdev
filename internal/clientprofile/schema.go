package clientprofile

import (
	"sync"

	"github.com/phillarmonic/lspdev/internal/metamodel"
	"github.com/phillarmonic/lspdev/internal/metamodel/data"
	"github.com/phillarmonic/lspdev/internal/shape"
)

const clientCapabilities = "ClientCapabilities"

// schema indexes one metaModel version for trimming and generation.
type schema struct {
	model     *metamodel.Model
	validator *shape.Validator
	structs   map[string]*metamodel.Structure
	aliases   map[string]*metamodel.TypeAlias
	enums     map[string]*metamodel.Enumeration
	props     map[string][]metamodel.Property
	mu        sync.Mutex
}

var (
	schemasMu sync.Mutex
	schemas   = map[string]*schema{}
)

// schemaFor loads and indexes the metaModel for spec, once per version.
func schemaFor(spec string) (*schema, error) {
	schemasMu.Lock()
	defer schemasMu.Unlock()
	if s, ok := schemas[spec]; ok {
		return s, nil
	}
	if _, err := data.Bytes(spec); err != nil {
		return nil, err
	}
	m, err := metamodel.Load(spec)
	if err != nil {
		return nil, err
	}
	s := &schema{
		model:     m,
		validator: shape.New(m, shape.Options{}),
		structs:   map[string]*metamodel.Structure{},
		aliases:   map[string]*metamodel.TypeAlias{},
		enums:     map[string]*metamodel.Enumeration{},
		props:     map[string][]metamodel.Property{},
	}
	for i := range m.Structures {
		s.structs[m.Structures[i].Name] = &m.Structures[i]
	}
	for i := range m.TypeAliases {
		s.aliases[m.TypeAliases[i].Name] = &m.TypeAliases[i]
	}
	for i := range m.Enumerations {
		s.enums[m.Enumerations[i].Name] = &m.Enumerations[i]
	}
	schemas[spec] = s
	return s, nil
}

// properties returns a structure's own and inherited properties, parents
// first; a redeclared property replaces the inherited one.
func (s *schema) properties(name string) []metamodel.Property {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.propertiesLocked(name)
}

func (s *schema) propertiesLocked(name string) []metamodel.Property {
	if p, ok := s.props[name]; ok {
		return p
	}
	st := s.structs[name]
	if st == nil {
		return nil
	}
	var props []metamodel.Property
	for _, parent := range append(append([]metamodel.Type{}, st.Extends...), st.Mixins...) {
		props = mergeProps(props, s.propertiesLocked(parent.Name))
	}
	props = mergeProps(props, st.Properties)
	s.props[name] = props
	return props
}

func mergeProps(into, add []metamodel.Property) []metamodel.Property {
	out := append([]metamodel.Property{}, into...)
	for _, p := range add {
		replaced := false
		for i := range out {
			if out[i].Name == p.Name {
				out[i], replaced = p, true
				break
			}
		}
		if !replaced {
			out = append(out, p)
		}
	}
	return out
}

// objectProps returns the properties of t when it describes an object, and
// false when it does not.
func (s *schema) objectProps(t *metamodel.Type) ([]metamodel.Property, bool) {
	switch t.Kind {
	case metamodel.KindLiteral:
		return t.Literal.Properties, true
	case metamodel.KindAnd:
		var props []metamodel.Property
		for i := range t.Items {
			p, ok := s.objectProps(&t.Items[i])
			if !ok {
				return nil, false
			}
			props = mergeProps(props, p)
		}
		return props, true
	case metamodel.KindReference:
		if _, ok := s.structs[t.Name]; ok {
			return s.properties(t.Name), true
		}
		if a, ok := s.aliases[t.Name]; ok && !opaque(t.Name) {
			return s.objectProps(&a.Type)
		}
	}
	return nil, false
}

// opaque reports the aliases for arbitrary JSON, whose contents lspdev
// never trims or generates.
func opaque(name string) bool {
	return name == "LSPAny" || name == "LSPObject" || name == "LSPArray"
}
