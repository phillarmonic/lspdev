package schema

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Issue is one problem in a suite, at a JSON pointer.
type Issue struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (i Issue) String() string {
	if i.Path == "" || i.Path == "/" {
		return i.Message
	}
	return i.Path + ": " + i.Message
}

// Error lists every problem found in a suite. An invalid suite never runs.
// It exits with the usage class.
type Error struct {
	File   string  `json:"file"`
	Issues []Issue `json:"issues"`
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.File)
	if len(e.Issues) == 1 {
		b.WriteString(": " + e.Issues[0].String())
		return b.String()
	}
	b.WriteString(": " + strconv.Itoa(len(e.Issues)) + " problems")
	for _, is := range e.Issues {
		b.WriteString("\n  " + is.String())
	}
	return b.String()
}

// ExitClass makes an invalid suite a usage error.
func (e *Error) ExitClass() int { return errclass.ExitUsage }

// sortIssues orders issues by path, then message, and drops duplicates, so
// the report reads top to bottom like the document.
func sortIssues(issues []Issue) []Issue {
	slices.SortStableFunc(issues, func(a, b Issue) int {
		return cmp.Or(comparePointers(a.Path, b.Path), cmp.Compare(a.Message, b.Message))
	})
	return slices.Compact(issues)
}

// comparePointers orders JSON pointers token by token, numbers numerically.
func comparePointers(a, b string) int {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	for i := range min(len(as), len(bs)) {
		if c := compareToken(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(as), len(bs))
}

func compareToken(a, b string) int {
	an, aerr := strconv.Atoi(a)
	bn, berr := strconv.Atoi(b)
	if aerr == nil && berr == nil {
		return cmp.Compare(an, bn)
	}
	return cmp.Compare(a, b)
}
