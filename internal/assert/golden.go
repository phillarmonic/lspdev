package assert

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	json "encoding/json/v2"

	"github.com/phillarmonic/lspdev/internal/scenario/schema"
	"github.com/phillarmonic/lspdev/internal/unidiff"
)

// GoldenJSON is how lspdev writes a JSON golden file: indented by two
// spaces, object members sorted, and a final newline. The same value
// always gives the same bytes, so golden files only change in review
// when the server's answer does.
func GoldenJSON(v any) []byte { return []byte(pretty(v)) }

// golden compares want against the file at path, relative to dir. With
// update, a missing or different file is rewritten and the assertion
// passes, saying so.
type golden struct {
	matcher, path, file, dir string
	update                   bool
}

func (g golden) abs() string { return filepath.Join(g.dir, filepath.FromSlash(g.file)) }

// read returns the file, or nil when it does not exist.
func (g golden) read() ([]byte, error) {
	b, err := os.ReadFile(g.abs()) // #nosec G304 -- a golden file the suite names
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

func (g golden) write(b []byte) error {
	if err := os.MkdirAll(filepath.Dir(g.abs()), 0o750); err != nil {
		return err
	}
	return os.WriteFile(g.abs(), b, 0o600)
}

// missing is the result for a golden file that does not exist.
func (g golden) missing(want []byte) Result {
	if !g.update {
		return fail(g.matcher, g.path, "golden file %s does not exist; run with --update to create it", g.file)
	}
	return g.rewrite(want, "created")
}

// differs is the result for a golden file whose content is not want.
func (g golden) differs(have, want []byte, what string) Result {
	if g.update {
		return g.rewrite(want, "updated")
	}
	r := fail(g.matcher, g.path, "%s differs from golden file %s", what, g.file)
	r.Diff = unidiff.Diff(g.file, "actual", string(have), string(want))
	return r
}

func (g golden) rewrite(want []byte, verb string) Result {
	if err := g.write(want); err != nil {
		return fail(g.matcher, g.path, "write %s: %v", g.file, err)
	}
	r := pass(g.matcher, g.path)
	r.Updated, r.Message = true, verb+" "+g.file
	return r
}

func evalGolden(a *schema.Assertion, ctx *Context) Result {
	g := golden{matcher: "golden", path: a.Path, file: a.Golden, dir: ctx.Dir, update: ctx.Update}
	actual, err := at(ctx.Result, a.Path)
	if err != nil {
		return fail("golden", a.Path, "%v", err)
	}
	actual = prune(actual, a.Ignore)
	want := GoldenJSON(actual)
	have, err := g.read()
	switch {
	case err != nil:
		return fail("golden", a.Path, "read %s: %v", g.file, err)
	case have == nil:
		return g.missing(want)
	}
	var expected any
	if err := json.Unmarshal(have, &expected); err != nil {
		if g.update {
			return g.rewrite(want, "replaced")
		}
		return fail("golden", a.Path, "golden file %s is not JSON: %v", g.file, err)
	}
	// Ignored paths are dropped from the file too, so a golden written
	// before a field was ignored still matches.
	if equalJSON(prune(expected, a.Ignore), actual) {
		return pass("golden", a.Path)
	}
	return g.differs(GoldenJSON(prune(expected, a.Ignore)), want, "the value")
}

func evalFiles(files map[string]string, ctx *Context) Result {
	var failures []Result
	updated := []string{}
	for _, doc := range slices.Sorted(maps.Keys(files)) {
		g := golden{matcher: "files", path: doc, file: files[doc], dir: ctx.Dir, update: ctx.Update}
		text, err := ctx.Docs.Text(doc)
		if err != nil {
			failures = append(failures, fail("files", doc, "%v", err))
			continue
		}
		have, err := g.read()
		var r Result
		switch {
		case err != nil:
			r = fail("files", doc, "read %s: %v", g.file, err)
		case have == nil:
			r = g.missing([]byte(text))
		case string(have) == text:
			continue
		default:
			r = g.differs(have, []byte(text), doc)
		}
		if r.Updated {
			updated = append(updated, r.Message)
		}
		if !r.Passed {
			failures = append(failures, r)
		}
	}
	switch len(failures) {
	case 0:
		r := pass("files", "")
		if len(updated) > 0 {
			r.Updated = true
			r.Message = fmt.Sprint(updated)
		}
		return r
	case 1:
		return failures[0]
	}
	r := fail("files", "", "%d documents differ from their golden files", len(failures))
	for _, f := range failures {
		r.Diff += f.Message + "\n" + f.Diff
	}
	return r
}
