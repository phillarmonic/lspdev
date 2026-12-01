package gen

import (
	"fmt"
	"strings"
	"unicode"
)

// initialisms are rewritten when a field name ends in them, so documentUri
// becomes DocumentURI.
var initialisms = map[string]string{"Uri": "URI", "Id": "ID", "Url": "URL"}

// exported turns a metaModel identifier into an exported Go identifier.
func exported(name string) string {
	if base, ok := strings.CutPrefix(name, "_"); ok {
		return exported(base) + "Base"
	}
	var b strings.Builder
	upper := true
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			upper = true
			continue
		}
		if upper {
			r = unicode.ToUpper(r)
			upper = false
		}
		b.WriteRune(r)
	}
	s := b.String()
	if s != "" && unicode.IsDigit(rune(s[0])) {
		s = "N" + s
	}
	return s
}

// fieldName is the Go field name for a property.
func fieldName(prop string) string {
	s := exported(prop)
	for from, to := range initialisms {
		if base, ok := strings.CutSuffix(s, from); ok {
			return base + to
		}
	}
	return s
}

// methodIdent is the identifier stem for a method: textDocument/hover
// becomes TextDocumentHover and $/progress becomes Progress.
func methodIdent(method string) string {
	return exported(strings.TrimPrefix(method, "$/"))
}

// names hands out unique Go identifiers in one package.
type names map[string]bool

// reserve takes name and fails when it is already taken.
func (n names) reserve(name string) error {
	if n[name] {
		return fmt.Errorf("identifier %s is generated twice", name)
	}
	n[name] = true
	return nil
}

// docLines renders documentation as Go comment lines with the given indent.
func docLines(b *strings.Builder, indent, doc, deprecated string, proposed bool) {
	doc = strings.TrimSpace(strings.ReplaceAll(doc, "\r", ""))
	if doc != "" {
		for line := range strings.SplitSeq(doc, "\n") {
			writeComment(b, indent, line)
		}
	}
	if proposed {
		if doc != "" {
			writeComment(b, indent, "")
		}
		writeComment(b, indent, "Proposed: this is not final in the specification.")
	}
	if deprecated != "" {
		if doc != "" || proposed {
			writeComment(b, indent, "")
		}
		writeComment(b, indent, "Deprecated: "+strings.ReplaceAll(deprecated, "\n", " "))
	}
}

func writeComment(b *strings.Builder, indent, line string) {
	line = strings.TrimRightFunc(line, unicode.IsSpace)
	if line == "" {
		fmt.Fprintf(b, "%s//\n", indent)
		return
	}
	fmt.Fprintf(b, "%s// %s\n", indent, line)
}
