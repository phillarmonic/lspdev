package protocol

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
)

type nullState uint8

const (
	stateAbsent nullState = iota
	stateNull
	stateValue
)

// Nullable is a metaModel "T | null". It tells three states apart, so an
// optional nullable property round-trips exactly:
//
//   - absent: the zero value; omitted from an omitzero field, encoded as
//     null where the property is required
//   - null: built with NullOf
//   - a value: built with Some
type Nullable[T any] struct {
	value T
	state nullState
}

// Some returns a Nullable holding v.
func Some[T any](v T) Nullable[T] { return Nullable[T]{value: v, state: stateValue} }

// NullOf returns an explicit null.
func NullOf[T any]() Nullable[T] { return Nullable[T]{state: stateNull} }

// Get returns the value and whether one is present.
func (n Nullable[T]) Get() (T, bool) { return n.value, n.state == stateValue }

// IsNull reports whether n holds null, explicit or absent.
func (n Nullable[T]) IsNull() bool { return n.state != stateValue }

// IsZero reports whether n is absent, which omitzero fields omit.
func (n Nullable[T]) IsZero() bool { return n.state == stateAbsent }

// MarshalJSONTo writes the value, or null when there is none.
func (n Nullable[T]) MarshalJSONTo(enc *jsontext.Encoder) error {
	if n.state != stateValue {
		return enc.WriteToken(jsontext.Null)
	}
	return json.MarshalEncode(enc, n.value)
}

// UnmarshalJSONFrom reads null or a value.
func (n *Nullable[T]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if dec.PeekKind() == 'n' {
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		*n = NullOf[T]()
		return nil
	}
	var v T
	if err := json.UnmarshalDecode(dec, &v); err != nil {
		return err
	}
	*n = Some(v)
	return nil
}
