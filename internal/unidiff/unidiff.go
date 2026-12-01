// Package unidiff renders the difference between two texts as a unified
// diff, the format `diff -u` and `git diff` print.
package unidiff

import (
	"fmt"
	"strconv"
	"strings"
)

// Context is the number of unchanged lines shown around each change.
const Context = 3

type op struct {
	line string
	kind byte // ' ', '-', or '+'
}

// Diff returns the unified diff from a to b, labelled with the two names,
// or "" when the texts are equal.
func Diff(oldName, newName, a, b string) string {
	if a == b {
		return ""
	}
	ops := lineOps(split(a), split(b))
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", oldName, newName)
	for _, h := range hunks(ops) {
		writeHunk(&out, ops, h)
	}
	return out.String()
}

// split cuts s into lines that keep their line terminators.
func split(s string) []string {
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// lineOps aligns a and b on their longest common subsequence of lines.
// The common prefix and suffix are matched first, so the quadratic table
// only covers the region that changed.
func lineOps(a, b []string) []op {
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	am, bm := a[p:len(a)-s], b[p:len(b)-s]
	n, m := len(am), len(bm)
	lcs := make([][]int32, n+1)
	for i := range lcs {
		lcs[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if am[i] == bm[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	out := make([]op, 0, len(a)+len(b))
	for _, l := range a[:p] {
		out = append(out, op{line: l, kind: ' '})
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && am[i] == bm[j]:
			out = append(out, op{line: am[i], kind: ' '})
			i++
			j++
		case i < n && (j == m || lcs[i+1][j] >= lcs[i][j+1]):
			out = append(out, op{line: am[i], kind: '-'})
			i++
		default:
			out = append(out, op{line: bm[j], kind: '+'})
			j++
		}
	}
	for _, l := range a[len(a)-s:] {
		out = append(out, op{line: l, kind: ' '})
	}
	return out
}

// hunks groups changes that lie within 2*Context lines of each other and
// returns each group's [start, end) range in ops.
func hunks(ops []op) [][2]int {
	var out [][2]int
	for i := 0; i < len(ops); i++ {
		if ops[i].kind == ' ' {
			continue
		}
		start := max(0, i-Context)
		last := i
		for j := i + 1; j < len(ops) && j <= last+2*Context; j++ {
			if ops[j].kind != ' ' {
				last = j
			}
		}
		end := min(len(ops), last+Context+1)
		if n := len(out); n > 0 && start <= out[n-1][1] {
			out[n-1][1] = end
		} else {
			out = append(out, [2]int{start, end})
		}
		i = last
	}
	return out
}

func writeHunk(out *strings.Builder, ops []op, h [2]int) {
	aLine, bLine := 0, 0
	for _, o := range ops[:h[0]] {
		if o.kind != '+' {
			aLine++
		}
		if o.kind != '-' {
			bLine++
		}
	}
	aCount, bCount := 0, 0
	for _, o := range ops[h[0]:h[1]] {
		if o.kind != '+' {
			aCount++
		}
		if o.kind != '-' {
			bCount++
		}
	}
	fmt.Fprintf(out, "@@ -%s +%s @@\n", span(aLine, aCount), span(bLine, bCount))
	for _, o := range ops[h[0]:h[1]] {
		out.WriteByte(o.kind)
		out.WriteString(o.line)
		if !strings.HasSuffix(o.line, "\n") {
			out.WriteString("\n\\ No newline at end of file\n")
		}
	}
}

// span formats a hunk range: the start is 1-based, except that an empty
// range names the line before it.
func span(before, count int) string {
	start := before + 1
	if count == 0 {
		start = before
	}
	if count == 1 {
		return strconv.Itoa(start)
	}
	return fmt.Sprintf("%d,%d", start, count)
}
