package schema

import (
	"bytes"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"testing"
)

// TestPublishedCopyMatchesEmbeddedSchema guards the copy an editor fetches
// from the docs site. go:embed cannot reach outside the package, so the file
// exists twice and a silent drift would let an editor validate against a
// different document than the one lspdev ships.
func TestPublishedCopyMatchesEmbeddedSchema(t *testing.T) {
	published, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "schemas", "suite.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(published, FormalJSON) {
		t.Fatal("docs/schemas/suite.v1.json differs from internal/scenario/schema/suite.v1.json")
	}
}

// TestEmbeddedSchemaIsValidJSON keeps the published document parseable and
// pinned to the URL the docs site serves, so a `$schema` line in a suite
// resolves.
func TestEmbeddedSchemaIsValidJSON(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal(FormalJSON, &doc); err != nil {
		t.Fatal(err)
	}
	const want = "https://phillarmonic.github.io/lspdev/schemas/suite.v1.json"
	if got := doc["$id"]; got != want {
		t.Fatalf("$id %v does not name the published URL %s", got, want)
	}
}
