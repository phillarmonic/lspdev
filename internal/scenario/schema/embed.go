package schema

import _ "embed"

// FormalJSON is the published JSON Schema for suite documents
// (schema_version 1). Editors can use it for completion and checking.
//
//go:embed suite.v1.json
var FormalJSON []byte
