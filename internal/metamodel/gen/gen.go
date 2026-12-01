// Package gen turns a decoded metaModel into the Go source of one protocol
// version package, such as internal/protocol/lsp317. The output is a set of
// *_gen.go files that are never edited by hand.
package gen

import (
	"errors"
	"fmt"

	"github.com/phillarmonic/lspdev/internal/metamodel"
)

// Generated file names.
const (
	FileStructures = "structures_gen.go"
	FileEnums      = "enums_gen.go"
	FileAliases    = "aliases_gen.go"
	FileOrTypes    = "ortypes_gen.go"
	FileMethods    = "methods_gen.go"
)

// Generate returns the formatted Go files for package pkg, keyed by file
// name. The same model always produces the same bytes.
func Generate(m *metamodel.Model, pkg, version string) (map[string][]byte, error) {
	g, err := newGenerator(m)
	if err != nil {
		return nil, err
	}
	if err := g.resolveAll(); err != nil {
		return nil, err
	}
	bodies := map[string]string{
		FileStructures: g.emitStructures(),
		FileEnums:      g.emitEnums(),
		FileAliases:    g.emitAliases(),
		FileOrTypes:    g.emitOrTypes(),
		FileMethods:    g.emitMethods(version),
	}
	out := make(map[string][]byte, len(bodies))
	for name, body := range bodies {
		src, err := finish(pkg, version, body)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out[name] = src
	}
	return out, nil
}

// structDef is a Go struct to emit: a named structure, a structure literal,
// or the intersection of an "and" type.
type structDef struct {
	name       string
	properties []metamodel.Property
	fields     []field
	doc        metamodel.Common
}

type field struct {
	name     string
	json     string
	typ      resolved
	doc      metamodel.Common
	optional bool
}

// orDef is a Go sum type for an or-type with two or more non-null
// variants.
type orDef struct {
	name     string
	variants []resolved
	doc      metamodel.Common
}

// aliasDef is a Go type alias for a metaModel alias that is not an
// or-type.
type aliasDef struct {
	name   string
	target resolved
	doc    metamodel.Common
}

// methodDef is one request or notification.
type methodDef struct {
	partial      *resolved
	errorData    *resolved
	regOptions   *resolved
	ident        string
	method       string
	direction    metamodel.Direction
	regMethod    string
	params       resolved
	result       resolved
	doc          metamodel.Common
	notification bool
}

type generator struct {
	m       *metamodel.Model
	names   names
	structs map[string]*metamodel.Structure
	enums   map[string]*metamodel.Enumeration
	aliases map[string]*metamodel.TypeAlias

	// aliasTypes memoizes resolved aliases; inProgress guards cycles.
	aliasTypes map[string]resolved
	inProgress map[string]bool

	structDefs []*structDef
	orDefs     []*orDef
	aliasDefs  []*aliasDef
	methodDefs []*methodDef
}

func newGenerator(m *metamodel.Model) (*generator, error) {
	g := &generator{
		m:          m,
		names:      names{},
		structs:    map[string]*metamodel.Structure{},
		enums:      map[string]*metamodel.Enumeration{},
		aliases:    map[string]*metamodel.TypeAlias{},
		aliasTypes: map[string]resolved{},
		inProgress: map[string]bool{},
	}
	for i := range m.Structures {
		s := &m.Structures[i]
		g.structs[s.Name] = s
		if err := g.reserveType(s.Name); err != nil {
			return nil, err
		}
	}
	for i := range m.Enumerations {
		e := &m.Enumerations[i]
		g.enums[e.Name] = e
		if err := g.reserveType(e.Name); err != nil {
			return nil, err
		}
	}
	for i := range m.TypeAliases {
		a := &m.TypeAliases[i]
		g.aliases[a.Name] = a
		if err := g.reserveType(a.Name); err != nil {
			return nil, err
		}
	}
	for i := range m.Enumerations {
		e := &m.Enumerations[i]
		for _, v := range e.Values {
			if err := g.names.reserve(exported(e.Name) + exported(v.Name)); err != nil {
				return nil, fmt.Errorf("enumeration %s: %w", e.Name, err)
			}
		}
	}
	for _, r := range m.Requests {
		if err := g.names.reserve("Method" + methodIdent(r.Method)); err != nil {
			return nil, err
		}
	}
	for _, n := range m.Notifications {
		if err := g.names.reserve("Method" + methodIdent(n.Method)); err != nil {
			return nil, err
		}
	}
	return g, nil
}

// reserveType takes a type name together with its matcher and shape names.
func (g *generator) reserveType(name string) error {
	goName := exported(name)
	for _, n := range []string{goName, "match" + goName, "shape" + goName} {
		if err := g.names.reserve(n); err != nil {
			return err
		}
	}
	return nil
}

// claimType takes a synthesized type name and its helper names.
func (g *generator) claimType(ctx string) string {
	for i := 1; ; i++ {
		name := ctx
		if i > 1 {
			name = fmt.Sprintf("%s%d", ctx, i)
		}
		if !g.names[name] && !g.names["match"+name] && !g.names["shape"+name] {
			g.names[name], g.names["match"+name], g.names["shape"+name] = true, true, true
			return name
		}
	}
}

// resolveAll walks the model in metaModel order so synthesized names are
// stable.
func (g *generator) resolveAll() error {
	for i := range g.m.Structures {
		s := &g.m.Structures[i]
		props, err := g.flatten(s, map[string]bool{})
		if err != nil {
			return err
		}
		if _, err := g.addStruct(exported(s.Name), s.Common, props); err != nil {
			return fmt.Errorf("structure %s: %w", s.Name, err)
		}
	}
	for i := range g.m.TypeAliases {
		if _, err := g.resolveAlias(g.m.TypeAliases[i].Name); err != nil {
			return err
		}
	}
	for i := range g.m.Requests {
		if err := g.addRequest(&g.m.Requests[i]); err != nil {
			return fmt.Errorf("request %s: %w", g.m.Requests[i].Method, err)
		}
	}
	for i := range g.m.Notifications {
		if err := g.addNotification(&g.m.Notifications[i]); err != nil {
			return fmt.Errorf("notification %s: %w", g.m.Notifications[i].Method, err)
		}
	}
	return nil
}

// flatten returns the properties of s with those it extends and mixes in,
// parents first. A property redeclared lower down replaces the inherited one
// in place.
func (g *generator) flatten(s *metamodel.Structure, seen map[string]bool) ([]metamodel.Property, error) {
	if seen[s.Name] {
		return nil, fmt.Errorf("structure %s inherits from itself", s.Name)
	}
	seen[s.Name] = true
	defer delete(seen, s.Name)
	var props []metamodel.Property
	for _, parent := range append(append([]metamodel.Type{}, s.Extends...), s.Mixins...) {
		p, ok := g.structs[parent.Name]
		if parent.Kind != metamodel.KindReference || !ok {
			return nil, fmt.Errorf("%s: cannot inherit from %s %q", s.Name, parent.Kind, parent.Name)
		}
		inherited, err := g.flatten(p, seen)
		if err != nil {
			return nil, err
		}
		props = merge(props, inherited)
	}
	return merge(props, s.Properties), nil
}

func merge(into, add []metamodel.Property) []metamodel.Property {
	for _, p := range add {
		replaced := false
		for i := range into {
			if into[i].Name == p.Name {
				into[i] = p
				replaced = true
				break
			}
		}
		if !replaced {
			into = append(into, p)
		}
	}
	return into
}

// addStruct records a struct and resolves its fields.
func (g *generator) addStruct(name string, doc metamodel.Common, props []metamodel.Property) (*structDef, error) {
	d := &structDef{name: name, doc: doc, properties: props}
	g.structDefs = append(g.structDefs, d)
	taken := map[string]bool{}
	for _, p := range props {
		r, err := g.resolve(&p.Type, name+exported(p.Name))
		if err != nil {
			return nil, fmt.Errorf("property %s: %w", p.Name, err)
		}
		fn := fieldName(p.Name)
		if taken[fn] {
			return nil, fmt.Errorf("two properties map to field %s", fn)
		}
		taken[fn] = true
		d.fields = append(d.fields, field{name: fn, json: p.Name, optional: p.Optional, typ: r, doc: p.Common})
	}
	return d, nil
}

func (g *generator) addRequest(r *metamodel.Request) error {
	ident := methodIdent(r.Method)
	d := &methodDef{ident: ident, method: r.Method, direction: r.MessageDirection, doc: r.Common, regMethod: r.RegistrationMethod}
	var err error
	if d.params, err = g.resolveParams(r.Params, ident); err != nil {
		return err
	}
	if r.Result == nil {
		return errors.New("no result type")
	}
	if d.result, err = g.resolve(r.Result, ident+"Result"); err != nil {
		return err
	}
	if d.partial, err = g.resolveOptional(r.PartialResult, ident+"PartialResult"); err != nil {
		return err
	}
	if d.errorData, err = g.resolveOptional(r.ErrorData, ident+"ErrorData"); err != nil {
		return err
	}
	if d.regOptions, err = g.resolveOptional(r.RegistrationOptions, ident+"RegistrationOptions"); err != nil {
		return err
	}
	g.methodDefs = append(g.methodDefs, d)
	return nil
}

func (g *generator) addNotification(n *metamodel.Notification) error {
	ident := methodIdent(n.Method)
	d := &methodDef{ident: ident, notification: true, method: n.Method, direction: n.MessageDirection, doc: n.Common, regMethod: n.RegistrationMethod}
	var err error
	if d.params, err = g.resolveParams(n.Params, ident); err != nil {
		return err
	}
	if d.regOptions, err = g.resolveOptional(n.RegistrationOptions, ident+"RegistrationOptions"); err != nil {
		return err
	}
	g.methodDefs = append(g.methodDefs, d)
	return nil
}

func (g *generator) resolveParams(t *metamodel.Type, ident string) (resolved, error) {
	if t == nil {
		return resolved{expr: "protocol.NoParams", canon: "protocol.NoParams", match: "protocol.MatchAny"}, nil
	}
	return g.resolve(t, ident+"Params")
}

func (g *generator) resolveOptional(t *metamodel.Type, ctx string) (*resolved, error) {
	if t == nil {
		return nil, nil //nolint:nilnil // absent in the metaModel
	}
	r, err := g.resolve(t, ctx)
	return &r, err
}
