package shape

import (
	"strconv"
	"strings"

	"github.com/phillarmonic/lspdev/internal/metamodel"
)

// describe renders a type the way the specification writes it.
func describe(t *metamodel.Type) string {
	switch t.Kind {
	case metamodel.KindBase, metamodel.KindReference:
		return t.Name
	case metamodel.KindArray:
		return describe(t.Element) + "[]"
	case metamodel.KindMap:
		return "{ [key: " + describe(t.Key) + "]: " + describe(t.MapValue) + " }"
	case metamodel.KindStringLiteral:
		s, _ := t.Value.(string)
		return strconv.Quote(s)
	case metamodel.KindLiteral:
		names := make([]string, len(t.Literal.Properties))
		for i, p := range t.Literal.Properties {
			names[i] = p.Name
		}
		return "{ " + strings.Join(names, ", ") + " }"
	case metamodel.KindOr, metamodel.KindAnd, metamodel.KindTuple:
		sep := " | "
		if t.Kind == metamodel.KindAnd {
			sep = " & "
		}
		parts := make([]string, len(t.Items))
		for i := range t.Items {
			parts[i] = describe(&t.Items[i])
		}
		if t.Kind == metamodel.KindTuple {
			return "[" + strings.Join(parts, ", ") + "]"
		}
		return strings.Join(parts, sep)
	}
	return string(t.Kind)
}

// jsonKind names a JSON value kind for messages.
func jsonKind(k byte) string {
	switch k {
	case '"':
		return "string"
	case '0':
		return "number"
	case 't', 'f':
		return "boolean"
	case 'n':
		return "null"
	case '{':
		return "object"
	case '[':
		return "array"
	}
	return "invalid JSON"
}
