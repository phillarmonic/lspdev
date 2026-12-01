//go:build integration

package integration

import (
	"encoding/json/jsontext"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	appcheck "github.com/phillarmonic/lspdev/internal/app/check"
	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/metamodel/data"
)

// The reference calibration runs check against mature servers. Their
// error-level findings are either rule bugs or genuine server defects
// worth a written classification, so any one fails the test.

const messyGo = `package reference

import (
	"fmt"
	"os"
)

func   Report(items []interface{})  string{
	unused := 3
	label := fmt.Sprintf("%d items", "many")
	for i := 0; i < len(items); i++ {
	  _ = items[i]
	}
	return label + Missing
}
`

const messyTS = `import { readFileSync } from "fs";
import { total } from "./shapes";

export function   report(items: any[]):string{
    const unused = 3;
    let label: number = "many";
  for (let i = 0; i < items.length; i++) { void items[i]; }
    return label + missing;
}
`

// copyTree copies the regular files of src into a fresh temporary
// directory, so a check never writes beside the fixtures.
func copyTree(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dst, e.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// calibrate checks the workspace with the default client and LSP version
// and fails on every error-level violation.
func calibrate(t *testing.T, target session.Target, workspace string) *appcheck.Cell {
	t.Helper()
	cells, err := clientprofile.Matrix([]string{clientprofile.Default}, []string{data.DefaultVersion})
	if err != nil {
		t.Fatal(err)
	}
	target.Dir = workspace
	res, err := appcheck.Run(t.Context(), target, cells, appcheck.Options{Workspace: workspace, FailOn: engine.SeverityError})
	if res == nil {
		t.Fatalf("check: %v", err)
	}
	cell := res.Cells[0]
	if cell.Error != "" {
		t.Fatalf("the session ended early: %s", cell.Error)
	}
	for _, v := range cell.Report.Violations {
		if v.Severity == engine.SeverityError {
			t.Errorf("%s %s: %s", v.Rule, v.Method, v.Message)
		} else {
			t.Logf("%s %s %s: %s", v.Severity, v.Rule, v.Method, v.Message)
		}
	}
	return cell
}

// exercised fails t unless check sent method at least once.
func exercised(t *testing.T, cell *appcheck.Cell, methods ...string) {
	t.Helper()
	for _, m := range methods {
		sent := 0
		for _, u := range cell.Coverage {
			if u.Method == m {
				sent += u.Sent
			}
		}
		if sent == 0 {
			t.Errorf("%s was never sent", m)
		}
	}
}

// applied fails t unless at least one code action edited the sandbox.
func applied(t *testing.T, cell *appcheck.Cell) {
	t.Helper()
	n := 0
	for _, a := range cell.Actions {
		if a.Applied {
			n++
		}
	}
	if n == 0 {
		t.Errorf("no code action applied out of %d offered", len(cell.Actions))
	}
}

func TestReferenceGopls(t *testing.T) {
	gopls, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("gopls not on PATH")
	}
	target := session.Target{Argv: []string{gopls}}
	t.Run("clean", func(t *testing.T) {
		cell := calibrate(t, target, copyTree(t, "../../testdata/dogfood/reference/go"))
		exercised(t, cell, "textDocument/hover", "textDocument/definition", "textDocument/formatting", "textDocument/rename")
	})
	t.Run("diagnostics", func(t *testing.T) {
		dir := copyTree(t, "../../testdata/dogfood/reference/go")
		write(t, filepath.Join(dir, "messy.go"), messyGo)
		cell := calibrate(t, target, dir)
		exercised(t, cell, "textDocument/codeAction", "textDocument/formatting")
		applied(t, cell)
	})
}

// TestReferenceTypeScript needs typescript-language-server on PATH and a
// TypeScript 5 tsserver.js in LSPDEV_TSSERVER: TypeScript 7 ships no
// tsserver.js for the server to load.
func TestReferenceTypeScript(t *testing.T) {
	tsls, err := exec.LookPath("typescript-language-server")
	if err != nil {
		t.Skip("typescript-language-server not on PATH")
	}
	tsserver := os.Getenv("LSPDEV_TSSERVER")
	if tsserver == "" {
		t.Skip("set LSPDEV_TSSERVER to a TypeScript 5 tsserver.js to run this test")
	}
	opts, err := jsontext.AppendQuote(nil, tsserver)
	if err != nil {
		t.Fatal(err)
	}
	target := session.Target{
		Argv:        []string{tsls, "--stdio"},
		InitOptions: jsontext.Value(`{"tsserver":{"path":` + string(opts) + `}}`),
	}
	t.Run("clean", func(t *testing.T) {
		cell := calibrate(t, target, copyTree(t, "../../testdata/dogfood/reference/typescript"))
		exercised(t, cell, "textDocument/hover", "textDocument/definition", "textDocument/rename")
	})
	t.Run("diagnostics", func(t *testing.T) {
		dir := copyTree(t, "../../testdata/dogfood/reference/typescript")
		write(t, filepath.Join(dir, "messy.ts"), messyTS)
		cell := calibrate(t, target, dir)
		exercised(t, cell, "textDocument/codeAction", "textDocument/formatting")
		applied(t, cell)
	})
}
