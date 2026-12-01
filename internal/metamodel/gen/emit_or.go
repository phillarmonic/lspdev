package gen

import (
	"fmt"
	"strconv"
	"strings"
)

func (g *generator) emitOrTypes() string {
	var b strings.Builder
	for _, d := range g.orDefs {
		emitOr(&b, d)
	}
	return b.String()
}

func emitOr(b *strings.Builder, d *orDef) {
	exprs := make([]string, len(d.variants))
	matches := make([]string, len(d.variants))
	for i, v := range d.variants {
		exprs[i] = v.expr
		matches[i] = v.match
	}
	docLines(b, "", d.doc.Documentation, d.doc.Deprecated, d.doc.Proposed)
	if d.doc.Documentation != "" {
		b.WriteString("//\n")
	}
	fmt.Fprintf(b, "// %s holds one of: %s.\n", d.name, strings.Join(exprs, ", "))
	fmt.Fprintf(b, "// The zero value holds none and is omitted from optional fields.\n")
	fmt.Fprintf(b, "type %s struct {\n\tValue any\n}\n\n", d.name)
	fmt.Fprintf(b, "// IsZero reports whether no variant is set.\nfunc (o %s) IsZero() bool { return o.Value == nil }\n\n", d.name)

	fmt.Fprintf(b, "// MarshalJSONTo encodes the variant held in Value.\n")
	fmt.Fprintf(b, "func (o %s) MarshalJSONTo(enc *jsontext.Encoder) error {\n", d.name)
	fmt.Fprintf(b, "\tswitch o.Value.(type) {\n\tcase %s:\n\t\treturn json.MarshalEncode(enc, o.Value)\n\t}\n", strings.Join(exprs, ", "))
	fmt.Fprintf(b, "\treturn &protocol.VariantError{Type: %s, Value: o.Value}\n}\n\n", strconv.Quote(d.name))

	fmt.Fprintf(b, "// UnmarshalJSONFrom decodes the variant that best fits the JSON value.\n")
	fmt.Fprintf(b, "func (o *%s) UnmarshalJSONFrom(dec *jsontext.Decoder) error {\n", d.name)
	b.WriteString("\tv, err := dec.ReadValue()\n\tif err != nil {\n\t\treturn err\n\t}\n")
	fmt.Fprintf(b, "\tswitch protocol.Best(v, variants%s()...) {\n", d.name)
	for i, v := range d.variants {
		fmt.Fprintf(b, "\tcase %d:\n\t\tvar x %s\n\t\terr = json.Unmarshal(v, &x, dec.Options())\n\t\to.Value = x\n", i, v.expr)
	}
	fmt.Fprintf(b, "\tdefault:\n\t\treturn &protocol.VariantError{Type: %s, Kind: v.Kind()}\n\t}\n\treturn err\n}\n\n", strconv.Quote(d.name))

	fmt.Fprintf(b, "func variants%s() []protocol.Matcher {\n\treturn []protocol.Matcher{\n", d.name)
	for _, m := range matches {
		fmt.Fprintf(b, "\t\t%s,\n", m)
	}
	b.WriteString("\t}\n}\n\n")
	fmt.Fprintf(b, "func match%s(v jsontext.Value) int { return protocol.MatchOr(v, variants%s()...) }\n\n", d.name, d.name)
}
