package extract

import (
	"html"
	"regexp"
	"strings"
)

// block is a run of prose that sentences are split from, with the heading it
// sits under.
type block struct {
	file    string
	anchor  string
	section string
	text    string
}

var (
	headingRE     = regexp.MustCompile(`^#{1,6}\s+(.*)$`)
	anchorNameRE  = regexp.MustCompile(`name="([^"]+)"`)
	tagRE         = regexp.MustCompile(`<[^>]*>`)
	linkRE        = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	listItemRE    = regexp.MustCompile(`^\s*(?:[-*+]|\d+\.)\s+`)
	commentMarkRE = regexp.MustCompile(`^\s*(?:/\*\*?|\*/|\*|//)\s?`)
	spaceRE       = regexp.MustCompile(`\s+`)
)

// splitBlocks groups expanded lines into prose blocks. Inside fenced code it
// keeps only comment text, which is where the spec documents interface
// members; code lines end the current block.
func splitBlocks(lines []line, fallbackAnchor string) []block {
	var (
		out     []block
		cur     []string
		curFile string
		anchor  = fallbackAnchor
		section = fallbackAnchor
		inFence bool
	)
	flush := func() {
		if len(cur) > 0 {
			out = append(out, block{file: curFile, anchor: anchor, section: section, text: clean(strings.Join(cur, " "))})
			cur = nil
		}
	}
	add := func(file, s string) {
		if len(cur) == 0 {
			curFile = file
		}
		cur = append(cur, s)
	}
	for _, l := range lines {
		t := l.text
		trimmed := strings.TrimSpace(t)
		if strings.HasPrefix(trimmed, "```") {
			flush()
			inFence = !inFence
			continue
		}
		if inFence {
			if !isComment(trimmed) {
				flush()
				continue
			}
			c := strings.TrimSpace(commentMarkRE.ReplaceAllString(trimmed, ""))
			if c == "" || strings.HasPrefix(c, "@") {
				flush()
				continue
			}
			add(l.file, c)
			continue
		}
		if m := headingRE.FindStringSubmatch(trimmed); m != nil {
			flush()
			if a := anchorNameRE.FindStringSubmatch(m[1]); a != nil {
				anchor = a[1]
				section = clean(m[1])
			}
			continue
		}
		switch {
		case trimmed == "":
			flush()
		case strings.HasPrefix(trimmed, "|"):
			flush()
			add(l.file, strings.ReplaceAll(trimmed, "|", " "))
			flush()
		case strings.HasPrefix(trimmed, "<div") || strings.HasPrefix(trimmed, "</div"):
			flush()
		case listItemRE.MatchString(t):
			flush()
			add(l.file, listItemRE.ReplaceAllString(t, ""))
		default:
			add(l.file, trimmed)
		}
	}
	flush()
	return out
}

func isComment(s string) bool {
	return strings.HasPrefix(s, "/*") || strings.HasPrefix(s, "*") || strings.HasPrefix(s, "//")
}

// clean drops markup and collapses whitespace.
func clean(s string) string {
	s = linkRE.ReplaceAllString(s, "$1")
	s = tagRE.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "**", "")
	return strings.TrimSpace(spaceRE.ReplaceAllString(s, " "))
}
