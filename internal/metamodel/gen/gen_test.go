package gen

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/metamodel"
	"github.com/phillarmonic/lspdev/internal/metamodel/data"
)

func pkgName(version string) string { return "lsp" + strings.ReplaceAll(version, ".", "") }

// TestGenerationIsDeterministicAndCurrent generates every version twice and
// requires identical output that also matches the committed files, so a
// stale internal/protocol package fails here before CI's diff check.
func TestGenerationIsDeterministicAndCurrent(t *testing.T) {
	for _, v := range data.Versions() {
		m, err := metamodel.Load(v)
		if err != nil {
			t.Fatal(err)
		}
		first, err := Generate(m, pkgName(v), v)
		if err != nil {
			t.Fatalf("%s: %v", v, err)
		}
		m2, _ := metamodel.Load(v)
		second, err := Generate(m2, pkgName(v), v)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join("..", "..", "protocol", pkgName(v))
		for name, src := range first {
			if !bytes.Equal(src, second[name]) {
				t.Errorf("%s/%s: two runs differ", v, name)
			}
			onDisk, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(src, onDisk) {
				t.Errorf("%s/%s is stale: run go generate ./internal/protocol/...", v, name)
			}
		}
	}
}

func TestNaming(t *testing.T) {
	cases := map[string]string{
		"_InitializeParams": "InitializeParamsBase",
		"textDocument":      "TextDocument",
		"utf-16":            "Utf16",
		"$/progress":        "Progress",
	}
	for in, want := range cases {
		if got := exported(in); got != want && methodIdent(in) != want {
			t.Errorf("exported(%q) = %q, want %q", in, got, want)
		}
	}
	if got := fieldName("documentUri"); got != "DocumentURI" {
		t.Errorf("fieldName = %q", got)
	}
	if got := methodIdent("textDocument/semanticTokens/full/delta"); got != "TextDocumentSemanticTokensFullDelta" {
		t.Errorf("methodIdent = %q", got)
	}
}

func TestUnsupportedShapesFail(t *testing.T) {
	m, err := metamodel.Parse([]byte(`{"metaData":{"version":"x"},"requests":[],"notifications":[],"enumerations":[],"typeAliases":[],
	"structures":[{"name":"S","properties":[{"name":"t","type":{"kind":"tuple","items":[{"kind":"base","name":"string"},{"kind":"base","name":"integer"}]}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(m, "p", "x"); err == nil {
		t.Error("mixed tuple should not generate")
	}
	m, _ = metamodel.Parse([]byte(`{"metaData":{"version":"x"},"requests":[],"notifications":[],"enumerations":[],"typeAliases":[],
	"structures":[{"name":"S","properties":[{"name":"r","type":{"kind":"reference","name":"Nope"}}]}]}`))
	if _, err := Generate(m, "p", "x"); err == nil {
		t.Error("dangling reference should not generate")
	}
}
