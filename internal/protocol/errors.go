package protocol

import (
	"encoding/json/jsontext"
	"fmt"
)

// VariantError reports a value that fits no variant of an or-type, or an
// or-type holding a Go value of a type it does not allow.
type VariantError struct {
	// Value is the Go value that was not allowed, when encoding.
	Value any
	Type  string
	// Kind is the JSON kind that matched nothing, when decoding.
	Kind jsontext.Kind
}

func (e *VariantError) Error() string {
	if e.Kind != 0 {
		return fmt.Sprintf("%s: JSON %s matches no variant", e.Type, e.Kind)
	}
	if e.Value == nil {
		return e.Type + ": no variant set"
	}
	return fmt.Sprintf("%s: %T is not a variant", e.Type, e.Value)
}
