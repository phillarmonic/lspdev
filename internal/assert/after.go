package assert

import (
	"fmt"
	"path/filepath"
	"strings"

	goldentree "github.com/phillarmonic/lspdev/internal/golden"
)

// evalAfter compares the whole workspace with the golden tree at dir,
// relative to the suite. With update, a missing or different tree is
// rewritten to match the workspace, and the assertion passes, saying so.
func evalAfter(dir string, ctx *Context) Result {
	files, err := ctx.Docs.Files()
	if err != nil {
		return fail("after", "", "read the workspace: %v", err)
	}
	abs := filepath.Join(ctx.Dir, filepath.FromSlash(dir))
	mismatches, err := goldentree.Compare(abs, files)
	switch {
	case goldentree.IsNotExist(err) && !ctx.Update:
		return fail("after", "", "golden directory %s does not exist; run with --update to create it", dir)
	case err != nil && !goldentree.IsNotExist(err):
		return fail("after", "", "read %s: %v", dir, err)
	case err == nil && len(mismatches) == 0:
		return pass("after", "")
	}
	if ctx.Update {
		verb := "updated"
		if err != nil {
			verb = "created"
		}
		if werr := goldentree.Write(abs, files); werr != nil {
			return fail("after", "", "write %s: %v", dir, werr)
		}
		r := pass("after", "")
		r.Updated, r.Message = true, verb+" "+dir
		return r
	}
	var names []string
	var diff strings.Builder
	for _, m := range mismatches {
		names = append(names, fmt.Sprintf("%s (%s)", m.Path, m.Change))
		diff.WriteString(m.Diff)
	}
	r := fail("after", "", "the workspace differs from golden directory %s: %s", dir, strings.Join(names, ", "))
	r.Diff = diff.String()
	return r
}
