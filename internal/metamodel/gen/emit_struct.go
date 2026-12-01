package gen

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/phillarmonic/lspdev/internal/metamodel"
)

func (g *generator) emitStructures() string {
	var b strings.Builder
	for _, d := range g.structDefs {
		emitStruct(&b, d)
	}
	return b.String()
}

func emitStruct(b *strings.Builder, d *structDef) {
	docLines(b, "", d.doc.Documentation, d.doc.Deprecated, d.doc.Proposed)
	fmt.Fprintf(b, "type %s struct {\n", d.name)
	for i, f := range d.fields {
		if i > 0 && (f.doc.Documentation != "" || f.doc.Deprecated != "") {
			b.WriteString("\n")
		}
		docLines(b, "\t", f.doc.Documentation, f.doc.Deprecated, f.doc.Proposed)
		typ, tag := f.typ.expr, f.json
		if f.optional {
			if f.typ.pointer {
				typ = "*" + typ
			}
			tag += ",omitzero"
		}
		fmt.Fprintf(b, "\t%s %s `json:%s`\n", f.name, typ, strconv.Quote(tag))
	}
	b.WriteString("}\n\n")

	var required, optional []string
	literals := map[string]string{}
	for _, p := range d.properties {
		if p.Optional {
			optional = append(optional, strconv.Quote(p.Name))
		} else {
			required = append(required, strconv.Quote(p.Name))
		}
		if p.Type.Kind == metamodel.KindStringLiteral {
			s, _ := p.Type.Value.(string)
			literals[p.Name] = s
		}
	}
	fmt.Fprintf(b, "var shape%s = protocol.Shape{\n", d.name)
	if len(required) > 0 {
		fmt.Fprintf(b, "\tRequired: []string{%s},\n", strings.Join(required, ", "))
	}
	if len(optional) > 0 {
		fmt.Fprintf(b, "\tOptional: []string{%s},\n", strings.Join(optional, ", "))
	}
	if len(literals) > 0 {
		b.WriteString("\tLiterals: map[string]string{")
		for i, k := range slices.Sorted(maps.Keys(literals)) {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "%s: %s", strconv.Quote(k), strconv.Quote(literals[k]))
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(b, "func match%s(v jsontext.Value) int { return protocol.MatchObject(v, &shape%s) }\n\n", d.name, d.name)
}
