// Package data embeds the official LSP metaModel files that every lspdev
// message shape is generated from. See PROVENANCE.md for their origin.
package data

import (
	"embed"
	"fmt"
	"slices"
)

//go:embed 3.17/metaModel.json 3.17/metaModel.schema.json 3.18/metaModel.json 3.18/metaModel.schema.json
var files embed.FS

// Upstream identifies the commit the embedded files were copied from.
const (
	UpstreamRepository = "https://github.com/microsoft/language-server-protocol"
	UpstreamCommit     = "6714b477746a6d4b29fb5510152a3b82206a2e16"
)

// Supported LSP specification versions, oldest first.
const (
	V317 = "3.17"
	V318 = "3.18"
)

// DefaultVersion is the version lspdev uses when none is chosen.
const DefaultVersion = V317

var versions = []string{V317, V318}

// Versions returns the supported specification versions, oldest first.
func Versions() []string { return slices.Clone(versions) }

// Bytes returns the embedded metaModel.json for version.
func Bytes(version string) ([]byte, error) {
	return read(version, "metaModel.json")
}

// SchemaBytes returns the embedded metaModel.schema.json for version.
func SchemaBytes(version string) ([]byte, error) {
	return read(version, "metaModel.schema.json")
}

func read(version, name string) ([]byte, error) {
	if !slices.Contains(versions, version) {
		return nil, fmt.Errorf("unsupported LSP version %q (supported: %v)", version, versions)
	}
	return files.ReadFile(version + "/" + name)
}
