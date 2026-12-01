package shape

import (
	"encoding/json/jsontext"
	"fmt"
	"sync"

	"github.com/phillarmonic/lspdev/internal/metamodel"
)

// Options configure a Validator.
type Options struct {
	// Strict reports unknown properties as errors instead of info.
	Strict bool
}

// Validator checks values against the types of one metaModel version.
type Validator struct {
	model    *metamodel.Model
	structs  map[string]*metamodel.Structure
	enums    map[string]*metamodel.Enumeration
	aliases  map[string]*metamodel.TypeAlias
	requests map[string]*metamodel.Request
	notifs   map[string]*metamodel.Notification
	// props caches properties. Engines share validators across sessions
	// that run at once, so it is concurrent-safe; a race only computes an
	// entry twice.
	props sync.Map // string -> []metamodel.Property
	opts  Options
}

// New indexes m for validation.
func New(m *metamodel.Model, opts Options) *Validator {
	v := &Validator{
		model:    m,
		structs:  map[string]*metamodel.Structure{},
		enums:    map[string]*metamodel.Enumeration{},
		aliases:  map[string]*metamodel.TypeAlias{},
		requests: map[string]*metamodel.Request{},
		notifs:   map[string]*metamodel.Notification{},
		opts:     opts,
	}
	for i := range m.Structures {
		v.structs[m.Structures[i].Name] = &m.Structures[i]
	}
	for i := range m.Enumerations {
		v.enums[m.Enumerations[i].Name] = &m.Enumerations[i]
	}
	for i := range m.TypeAliases {
		v.aliases[m.TypeAliases[i].Name] = &m.TypeAliases[i]
	}
	for i := range m.Requests {
		v.requests[m.Requests[i].Method] = &m.Requests[i]
	}
	for i := range m.Notifications {
		v.notifs[m.Notifications[i].Method] = &m.Notifications[i]
	}
	return v
}

// Model returns the metaModel the validator checks against.
func (v *Validator) Model() *metamodel.Model { return v.model }

// Validate checks value against t.
func (v *Validator) Validate(value jsontext.Value, t *metamodel.Type) []Violation {
	if !value.IsValid() {
		return []Violation{{Kind: InvalidJSON, Severity: SeverityError, Expected: describe(t), Message: "value is not valid JSON"}}
	}
	var out []Violation
	v.check(value, t, "", &out)
	return out
}

// ValidateNamed checks value against a named structure, enumeration, or
// alias.
func (v *Validator) ValidateNamed(value jsontext.Value, name string) ([]Violation, error) {
	if !v.known(name) {
		return nil, fmt.Errorf("no type %q in LSP %s", name, v.model.MetaData.Version)
	}
	return v.Validate(value, &metamodel.Type{Kind: metamodel.KindReference, Name: name}), nil
}

func (v *Validator) known(name string) bool {
	_, s := v.structs[name]
	_, e := v.enums[name]
	_, a := v.aliases[name]
	return s || e || a
}

// paramsType returns a method's params type; ok is false for an unknown
// method.
func (v *Validator) paramsType(method string) (t *metamodel.Type, ok bool) {
	if r, found := v.requests[method]; found {
		return r.Params, true
	}
	if n, found := v.notifs[method]; found {
		return n.Params, true
	}
	return nil, false
}

// Params checks the params of a request or notification. params is nil
// when the message has none.
func (v *Validator) Params(method string, params jsontext.Value) ([]Violation, error) {
	t, ok := v.paramsType(method)
	if !ok {
		return nil, fmt.Errorf("no method %q in LSP %s", method, v.model.MetaData.Version)
	}
	switch {
	case t == nil && params != nil:
		return []Violation{{Kind: UnexpectedParams, Severity: SeverityError, Message: method + " defines no params"}}, nil
	case t == nil:
		return nil, nil
	case params == nil:
		return []Violation{{Kind: MissingParams, Severity: SeverityError, Expected: describe(t), Message: method + " requires params"}}, nil
	}
	return v.Validate(params, t), nil
}

// Result checks a request's result.
func (v *Validator) Result(method string, result jsontext.Value) ([]Violation, error) {
	r, ok := v.requests[method]
	if !ok {
		return nil, fmt.Errorf("no request %q in LSP %s", method, v.model.MetaData.Version)
	}
	return v.Validate(result, r.Result), nil
}

// PartialResult checks one $/progress partial result of a request.
func (v *Validator) PartialResult(method string, value jsontext.Value) ([]Violation, error) {
	r, ok := v.requests[method]
	if !ok || r.PartialResult == nil {
		return nil, fmt.Errorf("request %q has no partial result in LSP %s", method, v.model.MetaData.Version)
	}
	return v.Validate(value, r.PartialResult), nil
}

// properties returns a structure's properties with inherited ones, parents
// first; a redeclared property replaces the inherited one.
func (v *Validator) properties(name string) []metamodel.Property {
	if p, ok := v.props.Load(name); ok {
		return p.([]metamodel.Property)
	}
	s := v.structs[name]
	var props []metamodel.Property
	for _, parent := range append(append([]metamodel.Type{}, s.Extends...), s.Mixins...) {
		props = merge(props, v.properties(parent.Name))
	}
	props = merge(props, s.Properties)
	v.props.Store(name, props)
	return props
}

func merge(into, add []metamodel.Property) []metamodel.Property {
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
