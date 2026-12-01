package gen

import (
	"fmt"
	"strconv"
	"strings"
)

func (g *generator) emitMethods(version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "// Version is the LSP specification version of this package.\nconst Version = %s\n\n", strconv.Quote(version))

	b.WriteString("// Typed descriptors for every request and notification.\nvar (\n")
	for _, d := range g.methodDefs {
		docLines(&b, "\t", d.doc.Documentation, d.doc.Deprecated, d.doc.Proposed)
		if d.notification {
			fmt.Fprintf(&b, "\tMethod%s = protocol.NotificationType[%s]{Method: %s}\n", d.ident, d.params.expr, strconv.Quote(d.method))
		} else {
			fmt.Fprintf(&b, "\tMethod%s = protocol.RequestType[%s, %s]{Method: %s}\n", d.ident, d.params.expr, d.result.expr, strconv.Quote(d.method))
		}
	}
	b.WriteString(")\n\n")

	fmt.Fprintf(&b, "// Methods is the method table of LSP %s, in metaModel order.\n", version)
	b.WriteString("var Methods = protocol.NewMethodTable([]protocol.Method{\n")
	for _, d := range g.methodDefs {
		kind := "protocol.Request"
		if d.notification {
			kind = "protocol.Notification"
		}
		fmt.Fprintf(&b, "\t{\n\t\tName: %s,\n\t\tKind: %s,\n\t\tDirection: protocol.Direction(%s),\n", strconv.Quote(d.method), kind, strconv.Quote(string(d.direction)))
		fmt.Fprintf(&b, "\t\tParams: reflect.TypeFor[%s](),\n", d.params.expr)
		if !d.notification {
			fmt.Fprintf(&b, "\t\tResult: reflect.TypeFor[%s](),\n", d.result.expr)
		}
		optionalType(&b, "PartialResult", d.partial)
		optionalType(&b, "ErrorData", d.errorData)
		if d.regMethod != "" {
			fmt.Fprintf(&b, "\t\tRegistrationMethod: %s,\n", strconv.Quote(d.regMethod))
		}
		optionalType(&b, "RegistrationOptions", d.regOptions)
		if d.doc.Since != "" {
			fmt.Fprintf(&b, "\t\tSince: %s,\n", strconv.Quote(d.doc.Since))
		}
		if d.doc.Proposed {
			b.WriteString("\t\tProposed: true,\n")
		}
		if d.doc.Deprecated != "" {
			fmt.Fprintf(&b, "\t\tDeprecated: %s,\n", strconv.Quote(d.doc.Deprecated))
		}
		b.WriteString("\t},\n")
	}
	b.WriteString("})\n")
	return b.String()
}

func optionalType(b *strings.Builder, field string, r *resolved) {
	if r != nil {
		fmt.Fprintf(b, "\t\t%s: reflect.TypeFor[%s](),\n", field, r.expr)
	}
}
