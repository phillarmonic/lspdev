// Package metamodel decodes the official LSP metaModel.json into Go values.
// The code generator in internal/metamodel/gen reads this model to emit the
// typed protocol packages under internal/protocol.
package metamodel

import (
	json "encoding/json/v2"
	"fmt"

	"github.com/phillarmonic/lspdev/internal/metamodel/data"
)

// Model is one version of the metaModel.
type Model struct {
	MetaData      MetaData       `json:"metaData"`
	Requests      []Request      `json:"requests"`
	Notifications []Notification `json:"notifications"`
	Structures    []Structure    `json:"structures"`
	Enumerations  []Enumeration  `json:"enumerations"`
	TypeAliases   []TypeAlias    `json:"typeAliases"`
}

// MetaData carries the specification version, for example "3.17.0".
type MetaData struct {
	Version string `json:"version"`
}

// Direction is the messageDirection of a request or notification.
type Direction string

// Message directions.
const (
	ClientToServer Direction = "clientToServer"
	ServerToClient Direction = "serverToClient"
	Both           Direction = "both"
)

// Common holds the metadata shared by every named metaModel entry.
type Common struct {
	Documentation string `json:"documentation,omitzero"`
	Since         string `json:"since,omitzero"`
	Deprecated    string `json:"deprecated,omitzero"`
	// SinceTags lists the versions the entry changed in (3.18 only).
	SinceTags []string `json:"sinceTags,omitzero"`
	Proposed  bool     `json:"proposed,omitzero"`
}

// Request is a JSON-RPC request.
type Request struct {
	Params              *Type     `json:"params,omitzero"`
	Result              *Type     `json:"result,omitzero"`
	PartialResult       *Type     `json:"partialResult,omitzero"`
	ErrorData           *Type     `json:"errorData,omitzero"`
	RegistrationOptions *Type     `json:"registrationOptions,omitzero"`
	Method              string    `json:"method"`
	TypeName            string    `json:"typeName,omitzero"`
	MessageDirection    Direction `json:"messageDirection"`
	RegistrationMethod  string    `json:"registrationMethod,omitzero"`
	ClientCapability    string    `json:"clientCapability,omitzero"`
	ServerCapability    string    `json:"serverCapability,omitzero"`
	Common
}

// Notification is a JSON-RPC notification.
type Notification struct {
	Params              *Type     `json:"params,omitzero"`
	RegistrationOptions *Type     `json:"registrationOptions,omitzero"`
	Method              string    `json:"method"`
	TypeName            string    `json:"typeName,omitzero"`
	MessageDirection    Direction `json:"messageDirection"`
	RegistrationMethod  string    `json:"registrationMethod,omitzero"`
	ClientCapability    string    `json:"clientCapability,omitzero"`
	ServerCapability    string    `json:"serverCapability,omitzero"`
	Common
}

// Structure is a named object type.
type Structure struct {
	Name       string     `json:"name"`
	Extends    []Type     `json:"extends,omitzero"`
	Mixins     []Type     `json:"mixins,omitzero"`
	Properties []Property `json:"properties"`
	Common
}

// Property is one member of a structure or structure literal.
type Property struct {
	Name string `json:"name"`
	Type Type   `json:"type"`
	Common
	Optional bool `json:"optional,omitzero"`
}

// Enumeration is a named set of string or integer values.
type Enumeration struct {
	Name   string             `json:"name"`
	Type   Type               `json:"type"`
	Values []EnumerationEntry `json:"values"`
	Common
	SupportsCustomValues bool `json:"supportsCustomValues,omitzero"`
}

// EnumerationEntry is one enumeration value. Value is a string or a number.
type EnumerationEntry struct {
	Value any    `json:"value"`
	Name  string `json:"name"`
	Common
}

// TypeAlias names another type.
type TypeAlias struct {
	Name string `json:"name"`
	Type Type   `json:"type"`
	Common
}

// Kind discriminates the shapes of Type.
type Kind string

// Type kinds.
const (
	KindBase           Kind = "base"
	KindReference      Kind = "reference"
	KindArray          Kind = "array"
	KindMap            Kind = "map"
	KindAnd            Kind = "and"
	KindOr             Kind = "or"
	KindTuple          Kind = "tuple"
	KindLiteral        Kind = "literal"
	KindStringLiteral  Kind = "stringLiteral"
	KindIntegerLiteral Kind = "integerLiteral"
	KindBooleanLiteral Kind = "booleanLiteral"
)

// Base type names.
const (
	BaseURI         = "URI"
	BaseDocumentURI = "DocumentUri"
	BaseInteger     = "integer"
	BaseUinteger    = "uinteger"
	BaseDecimal     = "decimal"
	BaseRegExp      = "RegExp"
	BaseString      = "string"
	BaseBoolean     = "boolean"
	BaseNull        = "null"
)

// Type is any metaModel type expression. Which fields are set depends on
// Kind.
type Type struct {
	// Value is the literal value of string, integer, and boolean literals.
	Value any `json:"-"`
	// Element is set for array types.
	Element *Type `json:"element,omitzero"`
	// Key and MapValue are set for map types.
	Key      *Type `json:"key,omitzero"`
	MapValue *Type `json:"-"`
	// Literal is set for structure literals.
	Literal *StructureLiteral `json:"-"`
	Kind    Kind              `json:"kind"`
	// Name is set for base and reference types.
	Name string `json:"name,omitzero"`
	// Items is set for and, or, and tuple types.
	Items []Type `json:"items,omitzero"`
}

// StructureLiteral is an anonymous object type.
type StructureLiteral struct {
	Properties []Property `json:"properties"`
	Common
}

// IsNull reports whether t is the base type null.
func (t *Type) IsNull() bool { return t.Kind == KindBase && t.Name == BaseNull }

// Load decodes the embedded metaModel for version.
func Load(version string) (*Model, error) {
	b, err := data.Bytes(version)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse decodes a metaModel document.
func Parse(b []byte) (*Model, error) {
	var m Model
	if err := json.Unmarshal(b, &m, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("decode metaModel: %w", err)
	}
	return &m, nil
}
