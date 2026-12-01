// Package extract turns the LSP specification markdown into a requirement
// catalog. It reads the upstream repository through an fs.FS rooted at the
// repository root, so tests can feed it an in-memory tree.
package extract

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

// line is one line of the expanded specification with the file it came from.
type line struct {
	file string
	text string
}

var includeRE = regexp.MustCompile(`^\s*\{%\s*(include|include_relative)\s+(\S+)\s*%\}\s*$`)

// expander inlines Jekyll include directives in document order.
type expander struct {
	fsys    fs.FS
	visited map[string]bool
	lines   []line
}

// expand reads entry and every file it includes, then appends any other
// markdown file under dir that no include reached, in lexical order.
func expand(fsys fs.FS, dir, entry string) ([]line, error) {
	e := &expander{fsys: fsys, visited: map[string]bool{}}
	if err := e.file(path.Join(dir, entry), 0); err != nil {
		return nil, err
	}
	err := fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".md") || e.visited[p] {
			return nil
		}
		return e.file(p, 0)
	})
	return e.lines, err
}

func (e *expander) file(p string, depth int) error {
	if depth > 16 {
		return fmt.Errorf("include depth exceeded at %s", p)
	}
	if e.visited[p] {
		return nil
	}
	e.visited[p] = true
	b, err := fs.ReadFile(e.fsys, p)
	if err != nil {
		return err
	}
	b = stripFrontMatter(b)
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		t := strings.TrimRight(sc.Text(), "\r")
		if m := includeRE.FindStringSubmatch(t); m != nil {
			target := path.Join("_includes", m[2])
			if m[1] == "include_relative" {
				target = path.Join(path.Dir(p), m[2])
			}
			if err := e.file(target, depth+1); err != nil {
				return err
			}
			continue
		}
		e.lines = append(e.lines, line{file: p, text: t})
	}
	return sc.Err()
}

func stripFrontMatter(b []byte) []byte {
	if !bytes.HasPrefix(b, []byte("---\n")) && !bytes.HasPrefix(b, []byte("---\r\n")) {
		return b
	}
	rest := b[3:]
	if i := bytes.Index(rest, []byte("\n---")); i >= 0 {
		rest = rest[i+4:]
		if j := bytes.IndexByte(rest, '\n'); j >= 0 {
			return rest[j+1:]
		}
		return nil
	}
	return b
}
