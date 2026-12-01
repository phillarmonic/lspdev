package shape

import (
	"fmt"
	"strings"
)

// Kind classifies a violation.
type Kind string

// Violation kinds.
const (
	// MissingProperty: a required property is absent.
	MissingProperty Kind = "missing-property"
	// WrongType: the JSON kind differs from the type's, such as a string
	// where a number belongs.
	WrongType Kind = "wrong-type"
	// OutOfRange: a number outside integer or uinteger range, or not
	// integral.
	OutOfRange Kind = "out-of-range"
	// UnknownEnumValue: a value outside an enumeration that does not
	// support custom values.
	UnknownEnumValue Kind = "unknown-enum-value"
	// LiteralMismatch: a value other than the string literal the type
	// requires.
	LiteralMismatch Kind = "literal-mismatch"
	// NullNotAllowed: null where the type is not nullable.
	NullNotAllowed Kind = "null-not-allowed"
	// UnknownProperty: a property the structure does not define. It is
	// informational unless the validator is strict, because structures stay
	// open for proposed fields.
	UnknownProperty Kind = "unknown-property"
	// WrongLength: a tuple with the wrong number of elements.
	WrongLength Kind = "wrong-length"
	// NoMatchingVariant: a value that fits no branch of an or-type. The
	// violation names the closest branch and its first mismatch.
	NoMatchingVariant Kind = "no-matching-variant"
	// MissingParams: a message without the params its method requires.
	MissingParams Kind = "missing-params"
	// UnexpectedParams: params on a method that defines none.
	UnexpectedParams Kind = "unexpected-params"
	// InvalidJSON: the value is not JSON at all.
	InvalidJSON Kind = "invalid-json"
)

// Kinds lists every violation kind.
var Kinds = []Kind{
	MissingProperty, WrongType, OutOfRange, UnknownEnumValue, LiteralMismatch,
	NullNotAllowed, UnknownProperty, WrongLength, NoMatchingVariant,
	MissingParams, UnexpectedParams, InvalidJSON,
}

// Severity of a violation.
type Severity string

// Severities.
const (
	SeverityError Severity = "error"
	SeverityInfo  Severity = "info"
)

// Violation is one mismatch between a JSON value and its metaModel type.
type Violation struct {
	// Cause is the first mismatch inside the closest branch, for
	// NoMatchingVariant.
	Cause *Violation `json:"cause,omitzero"`
	// Path is a JSON Pointer (RFC 6901) into the validated value.
	Path     string   `json:"path"`
	Kind     Kind     `json:"kind"`
	Severity Severity `json:"severity"`
	// Expected describes the type at Path, such as "Range" or "uinteger".
	Expected string `json:"expected,omitzero"`
	Message  string `json:"message"`
	// Branch names the closest or-type branch, for NoMatchingVariant.
	Branch string `json:"branch,omitzero"`
}

func (v Violation) String() string {
	path := v.Path
	if path == "" {
		path = "(root)"
	}
	s := fmt.Sprintf("%s %s: %s", path, v.Kind, v.Message)
	if v.Cause != nil {
		s += "; closest branch " + v.Branch + ": " + v.Cause.String()
	}
	return s
}

// Errors returns the error-severity violations.
func Errors(vs []Violation) []Violation {
	var out []Violation
	for _, v := range vs {
		if v.Severity == SeverityError {
			out = append(out, v)
		}
	}
	return out
}

// pointer appends one reference token to a JSON Pointer.
func pointer(base, token string) string {
	token = strings.ReplaceAll(token, "~", "~0")
	token = strings.ReplaceAll(token, "/", "~1")
	return base + "/" + token
}
