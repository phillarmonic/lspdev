// Package docgen keeps the rule tables in
// docs/reference/conformance-rules.md in step with the rule registry. The
// page's prose is written by hand; each family's table sits between a
// pair of markers and is generated:
//
//	<!-- rules:BASE -->
//	| ID | Severity | Rule | Section | Requirements |
//	...
//	<!-- /rules -->
//
// A test regenerates the page and fails when it differs, so a rule never
// ships undocumented.
package docgen

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
)

var block = regexp.MustCompile(`(?s)<!-- rules:([A-Z]+) -->\n.*?<!-- /rules -->`)

// Family returns the family part of a rule ID: BASE for LSP-BASE-001.
func Family(id string) string {
	parts := strings.Split(id, "-")
	if len(parts) != 3 {
		return ""
	}
	return parts[1]
}

// Render replaces every rules block in page with the table reg generates
// for its family. A family with rules but no block, or a block naming a
// family with no rules, is an error: either the page or the registry is
// missing something.
func Render(page string, reg *engine.Registry) (string, error) {
	byFamily := map[string][]engine.Meta{}
	for _, m := range reg.Metas("") {
		f := Family(m.ID)
		byFamily[f] = append(byFamily[f], m)
	}
	used := map[string]bool{}
	var missing []string
	out := block.ReplaceAllStringFunc(page, func(b string) string {
		f := block.FindStringSubmatch(b)[1]
		used[f] = true
		if len(byFamily[f]) == 0 {
			missing = append(missing, "the page has a block for "+f+", which has no rules")
		}
		return "<!-- rules:" + f + " -->\n" + Table(byFamily[f]) + "<!-- /rules -->"
	})
	for _, f := range slices.Sorted(maps.Keys(byFamily)) {
		if !used[f] {
			missing = append(missing, "no <!-- rules:"+f+" --> block for the "+f+" rules")
		}
	}
	if len(missing) > 0 {
		return "", fmt.Errorf("conformance-rules page: %s", strings.Join(missing, "; "))
	}
	return out, nil
}

// Table renders rules as a Markdown table, in ID order.
func Table(rules []engine.Meta) string {
	var b strings.Builder
	b.WriteString("| ID | Severity | Rule | Section | Versions | Requirements |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	for _, m := range rules {
		fmt.Fprintf(&b, "| `%s` | %s | %s | `%s` | %s | %s |\n",
			m.ID, m.Severity, cell(m.Title), m.Section, strings.Join(m.Versions, ", "), requirements(m.Requirements))
	}
	return b.String()
}

// requirements lists requirement IDs once each, without the version
// prefix when every version cites the same one.
func requirements(ids []string) string {
	perVersion := map[string][]string{}
	for _, id := range ids {
		v, req, _ := strings.Cut(id, "/")
		perVersion[req] = append(perVersion[req], v)
	}
	var out []string
	for _, id := range ids {
		v, req, _ := strings.Cut(id, "/")
		if len(perVersion[req]) > 1 {
			if perVersion[req][0] == v {
				out = append(out, "`"+req+"`")
			}
			continue
		}
		out = append(out, "`"+id+"`")
	}
	return strings.Join(out, ", ")
}

// cell escapes the characters that would break a table cell.
func cell(s string) string {
	return strings.ReplaceAll(s, "|", `\|`)
}
