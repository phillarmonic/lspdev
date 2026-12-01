package gen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/phillarmonic/lspdev/internal/metamodel"
)

func (g *generator) emitEnums() string {
	var b strings.Builder
	for i := range g.m.Enumerations {
		emitEnum(&b, &g.m.Enumerations[i])
	}
	return b.String()
}

func emitEnum(b *strings.Builder, e *metamodel.Enumeration) {
	name := exported(e.Name)
	base := baseTypes[e.Type.Name]
	docLines(b, "", e.Documentation, e.Deprecated, e.Proposed)
	fmt.Fprintf(b, "type %s %s\n\n", name, base.expr)
	b.WriteString("const (\n")
	var known []string
	seen := map[string]bool{}
	for _, v := range e.Values {
		lit := enumLiteral(v.Value)
		docLines(b, "\t", v.Documentation, v.Deprecated, v.Proposed)
		constName := name + exported(v.Name)
		fmt.Fprintf(b, "\t%s %s = %s\n", constName, name, lit)
		if !seen[lit] {
			seen[lit] = true
			known = append(known, constName)
		}
	}
	b.WriteString(")\n\n")
	fmt.Fprintf(b, "var known%s = []%s{%s}\n\n", name, name, strings.Join(known, ", "))
	fmt.Fprintf(b, "// IsKnown reports whether e is one of the values the specification defines.\n")
	if e.SupportsCustomValues {
		b.WriteString("// Other values are allowed: this enumeration supports custom values.\n")
	}
	fmt.Fprintf(b, "func (e %s) IsKnown() bool { return slices.Contains(known%s, e) }\n\n", name, name)
	fmt.Fprintf(b, "func match%s(v jsontext.Value) int { return protocol.MatchEnum(v, %s, known%s) }\n\n", name, base.match, name)
}

// enumLiteral renders an enumeration value as a Go constant.
func enumLiteral(v any) string {
	switch x := v.(type) {
	case string:
		return strconv.Quote(x)
	case float64:
		return strconv.FormatInt(int64(x), 10)
	}
	return fmt.Sprint(v)
}
