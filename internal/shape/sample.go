package shape

import (
	"bytes"
	"encoding/json/jsontext"

	"github.com/phillarmonic/lspdev/internal/metamodel"
)

// SampleOptions choose which valid instance Sample builds.
type SampleOptions struct {
	// Full includes optional properties and non-empty arrays and maps, up
	// to MaxDepth. Otherwise only required properties appear.
	Full bool
	// Variant picks or-type branches and enumeration values: the n-th
	// choice, wrapping around, so successive variants cover more branches.
	Variant int
	// MaxDepth bounds optional nesting in Full mode; 0 means 6.
	MaxDepth int
}

// Sample builds a JSON value that satisfies t. The probe battery and the
// fuzzer start from these values; tests use them to prove the validator
// and the generated types accept every shape the metaModel allows.
func (v *Validator) Sample(t *metamodel.Type, opts SampleOptions) jsontext.Value {
	if opts.MaxDepth == 0 {
		opts.MaxDepth = 6
	}
	var buf bytes.Buffer
	enc := jsontext.NewEncoder(&buf)
	s := sampler{v: v, opts: opts, enc: enc}
	s.write(t, 0)
	return jsontext.Value(bytes.TrimSpace(buf.Bytes()))
}

type sampler struct {
	v    *Validator
	enc  *jsontext.Encoder
	opts SampleOptions
}

func (s *sampler) token(t jsontext.Token) { _ = s.enc.WriteToken(t) }

func (s *sampler) deep(depth int) bool { return !s.opts.Full || depth >= s.opts.MaxDepth }

func (s *sampler) write(t *metamodel.Type, depth int) {
	switch t.Kind {
	case metamodel.KindBase:
		s.base(t.Name)
	case metamodel.KindReference:
		s.reference(t.Name, depth)
	case metamodel.KindArray:
		s.token(jsontext.BeginArray)
		if !s.deep(depth) {
			s.write(t.Element, depth+1)
		}
		s.token(jsontext.EndArray)
	case metamodel.KindMap:
		s.token(jsontext.BeginObject)
		if !s.deep(depth) {
			s.token(jsontext.String("file:///sample/key"))
			s.write(t.MapValue, depth+1)
		}
		s.token(jsontext.EndObject)
	case metamodel.KindTuple:
		s.token(jsontext.BeginArray)
		for i := range t.Items {
			s.write(&t.Items[i], depth+1)
		}
		s.token(jsontext.EndArray)
	case metamodel.KindStringLiteral:
		lit, _ := t.Value.(string)
		s.token(jsontext.String(lit))
	case metamodel.KindLiteral:
		s.object(t.Literal.Properties, depth)
	case metamodel.KindAnd:
		var props []metamodel.Property
		for _, it := range t.Items {
			props = merge(props, s.v.properties(it.Name))
		}
		s.object(props, depth)
	case metamodel.KindOr:
		var branches []*metamodel.Type
		for i := range t.Items {
			if !t.Items[i].IsNull() {
				branches = append(branches, &t.Items[i])
			}
		}
		if len(branches) == 0 {
			s.token(jsontext.Null)
			return
		}
		s.write(branches[s.opts.Variant%len(branches)], depth)
	}
}

func (s *sampler) base(name string) {
	switch name {
	case metamodel.BaseURI, metamodel.BaseDocumentURI:
		s.token(jsontext.String("file:///sample/doc.txt"))
	case metamodel.BaseInteger:
		s.token(jsontext.Int(-1))
	case metamodel.BaseUinteger:
		s.token(jsontext.Uint(1))
	case metamodel.BaseDecimal:
		s.token(jsontext.Float(0.5))
	case metamodel.BaseBoolean:
		s.token(jsontext.True)
	case metamodel.BaseNull:
		s.token(jsontext.Null)
	default:
		s.token(jsontext.String("sample"))
	}
}

func (s *sampler) reference(name string, depth int) {
	if _, ok := s.v.structs[name]; ok {
		s.object(s.v.properties(name), depth)
		return
	}
	if e, ok := s.v.enums[name]; ok {
		switch x := e.Values[s.opts.Variant%len(e.Values)].Value.(type) {
		case string:
			s.token(jsontext.String(x))
		case float64:
			s.token(jsontext.Float(x))
		}
		return
	}
	if name == lspAny {
		if s.deep(depth) {
			s.token(jsontext.Int(1))
			return
		}
		_ = s.enc.WriteValue(jsontext.Value(`{"any":[1,"two",true,null,{"x":0.5}]}`))
		return
	}
	if a, ok := s.v.aliases[name]; ok {
		s.write(&a.Type, depth)
	}
}

func (s *sampler) object(props []metamodel.Property, depth int) {
	s.token(jsontext.BeginObject)
	for _, p := range props {
		if p.Optional && s.deep(depth) {
			continue
		}
		s.token(jsontext.String(p.Name))
		s.write(&p.Type, depth+1)
	}
	s.token(jsontext.EndObject)
}
