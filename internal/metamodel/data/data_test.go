package data

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"testing"
)

// Pinned hashes, matching PROVENANCE.md.
var pinned = map[string]string{
	"3.17/metaModel.json":        "c207890d9e0f54d8f9e462a924670f563423ec9af90a0a369645ff55384c8d6d",
	"3.17/metaModel.schema.json": "0f1e13ab507f0bf1e59c556f9beafabec89f5b2312c7da4a21dfb2833c65f1c7",
	"3.18/metaModel.json":        "ce9e95e3c2a1ef333f5b7d64be7c8d31138af736a3d128cd5d99165e9dd26a5d",
	"3.18/metaModel.schema.json": "0c18a4346b0d4af8f4ed7a168cae995bc8ce9b3df8f9fac93eb541d8acdf2f92",
}

func embedded(t *testing.T, rel string) []byte {
	t.Helper()
	ver, name := filepath.Split(rel)
	b, err := read(filepath.Clean(ver), name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEmbeddedFilesMatchPinnedHashes(t *testing.T) {
	for rel, want := range pinned {
		sum := sha256.Sum256(embedded(t, rel))
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s: sha256 %s, want %s", rel, got, want)
		}
	}
}

func TestMetaModelVersionsMatchDirectories(t *testing.T) {
	for _, v := range Versions() {
		b, err := Bytes(v)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			MetaData struct {
				Version string `json:"version"`
			} `json:"metaData"`
		}
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("%s: %v", v, err)
		}
		if m.MetaData.Version != v+".0" {
			t.Errorf("%s: metaData.version %q", v, m.MetaData.Version)
		}
		if _, err := SchemaBytes(v); err != nil {
			t.Error(err)
		}
	}
}

func TestUnsupportedVersion(t *testing.T) {
	for _, v := range []string{"3.16", "3.19", "", "../3.17"} {
		if _, err := Bytes(v); err == nil {
			t.Errorf("%q: expected error", v)
		}
	}
}

// TestMatchesUpstream compares byte for byte with an upstream checkout when
// LSPDEV_SPEC_ROOT points at one.
func TestMatchesUpstream(t *testing.T) {
	root := os.Getenv("LSPDEV_SPEC_ROOT")
	if root == "" {
		t.Skip("LSPDEV_SPEC_ROOT not set")
	}
	for rel := range pinned {
		ver, name := filepath.Split(rel)
		up, err := os.ReadFile(filepath.Join(root, "_specifications", "lsp", ver, "metaModel", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(up, embedded(t, rel)) {
			t.Errorf("%s differs from upstream", rel)
		}
	}
}
