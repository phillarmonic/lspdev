package check

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/fixture"
)

// maxFileSize skips files too large to be useful probes.
const maxFileSize = 512 << 10

// file is one workspace file check opens.
type file struct {
	markers  *fixture.Fixture
	Path     string
	URI      string
	Language string
	Text     string
}

// skipDirs are never walked: version control and dependency trees.
var skipDirs = map[string]bool{"node_modules": true, "target": true, "__pycache__": true}

// languages maps file extensions to the LSP language identifiers that
// differ from the extension.
var languages = map[string]string{
	"ts": "typescript", "tsx": "typescriptreact", "js": "javascript", "jsx": "javascriptreact",
	"py": "python", "rs": "rust", "rb": "ruby", "md": "markdown", "yml": "yaml", "sh": "shellscript",
	"cs": "csharp", "kt": "kotlin", "h": "c", "hpp": "cpp", "cc": "cpp", "ex": "elixir", "exs": "elixir",
}

// loadFiles walks dir for text files whose name or slash path relative
// to dir matches one of include (all files when include is empty), in
// lexical order, keeping at most limit. Hidden directories and dependency
// trees are skipped, and so are binary files and files over 512 KiB.
// skippedCount says how many matching files the limit left out.
func loadFiles(dir string, include []string, limit int) (files []file, skippedCount int, err error) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, 0, errclass.Usage{Err: err, Msg: "--workspace " + dir + " is not a directory"}
	}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && (strings.HasPrefix(d.Name(), ".") || skipDirs[d.Name()]) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !matches(include, rel) {
			return nil
		}
		if fi, statErr := d.Info(); statErr != nil || fi.Size() > maxFileSize {
			return nil //nolint:nilerr // an unreadable or huge file is skipped, not fatal
		}
		f, ok, err := loadFile(p)
		switch {
		case !ok:
		case len(files) == limit:
			skippedCount++
		default:
			files = append(files, f)
		}
		return err
	})
	if err != nil {
		return nil, 0, errclass.Usage{Err: err, Msg: "read workspace " + dir}
	}
	if len(files) == 0 {
		return nil, 0, errclass.Usage{Msg: "--workspace " + dir + " has no text files to open" + includeHint(include)}
	}
	return files, skippedCount, nil
}

func includeHint(include []string) string {
	if len(include) == 0 {
		return ""
	}
	return " matching --include " + strings.Join(include, ", ")
}

func matches(include []string, rel string) bool {
	if len(include) == 0 {
		return true
	}
	for _, g := range include {
		if ok, _ := path.Match(g, rel); ok {
			return true
		}
		if ok, _ := path.Match(g, path.Base(rel)); ok {
			return true
		}
	}
	return false
}

// loadFile reads one file. Binary content is skipped. A file with
// well-formed fixture markers is opened with them stripped, and its
// markers become sample positions.
func loadFile(p string) (file, bool, error) {
	b, err := os.ReadFile(p) // #nosec G304 -- the user names the workspace to open
	if err != nil {
		return file{}, false, err
	}
	text := string(b)
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return file{}, false, nil
	}
	f := file{Path: p, URI: session.FileURI(p), Text: text}
	ext := strings.TrimPrefix(filepath.Ext(p), ".")
	f.Language = languages[ext]
	if f.Language == "" {
		f.Language = ext
	}
	if f.Language == "" {
		f.Language = "plaintext"
	}
	if fx, err := fixture.Parse(text, fixture.Options{File: p}); err == nil && len(fx.Names()) > 0 {
		f.markers, f.Text = fx, fx.Text()
	}
	return f, true, nil
}

// markerPositions resolves a file's markers in enc: a position marker
// where it stands, a range marker at its start.
func (f file) markerPositions(enc document.Encoding) map[string]document.Position {
	if f.markers == nil {
		return nil
	}
	out := map[string]document.Position{}
	for _, n := range f.markers.Names() {
		if p, err := f.markers.Position(n, enc); err == nil {
			out[n] = p
		} else if r, err := f.markers.Range(n, enc); err == nil {
			out[n] = r.Start
		}
	}
	return out
}
