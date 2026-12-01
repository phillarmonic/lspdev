package lspdevtest_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestAPIIsStable compares the package's exported declarations with
// testdata/api.txt. A change to the public API must update that file in
// the same commit: LSPDEV_UPDATE_API=1 go test ./lspdevtest rewrites it.
func TestAPIIsStable(t *testing.T) {
	got := exportedAPI(t)
	path := filepath.Join("testdata", "api.txt")
	if os.Getenv("LSPDEV_UPDATE_API") != "" {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("the exported API changed; review it and rerun with LSPDEV_UPDATE_API=1.\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func exportedAPI(t *testing.T) string {
	t.Helper()
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, e := range entries {
		if name := e.Name(); strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			f, perr := parser.ParseFile(fset, name, nil, 0)
			if perr != nil {
				t.Fatal(perr)
			}
			files = append(files, f)
		}
	}
	var lines []string
	render := func(node any) string {
		var b bytes.Buffer
		if err := printer.Fprint(&b, fset, node); err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(b.String()), " ")
	}
	for _, f := range files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() && (d.Recv == nil || exportedRecv(d.Recv)) {
					d.Body, d.Doc = nil, nil
					lines = append(lines, render(d))
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() {
							s.Doc, s.Comment = nil, nil
							stripComments(s.Type)
							lines = append(lines, "type "+render(s))
						}
					case *ast.ValueSpec:
						for _, n := range s.Names {
							if n.IsExported() {
								lines = append(lines, d.Tok.String()+" "+n.Name)
							}
						}
					}
				}
			}
		}
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n") + "\n"
}

func exportedRecv(l *ast.FieldList) bool {
	t := l.List[0].Type
	if s, ok := t.(*ast.StarExpr); ok {
		t = s.X
	}
	id, ok := t.(*ast.Ident)
	return ok && id.IsExported()
}

func stripComments(e ast.Expr) {
	if st, ok := e.(*ast.StructType); ok {
		for _, f := range st.Fields.List {
			f.Doc, f.Comment = nil, nil
		}
	}
}
