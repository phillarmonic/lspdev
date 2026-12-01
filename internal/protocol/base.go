package protocol

import (
	"encoding/json/jsontext"
	"errors"
)

// URI is the metaModel base type URI: a URI that is not necessarily a
// document.
type URI string

// DocumentURI is the metaModel base type DocumentUri: the URI of a text or
// notebook document.
type DocumentURI string

// NoParams is the params type of a message the metaModel defines without
// params, such as shutdown and exit.
type NoParams struct{}

// Null is the result type of a request whose only result is null, such as
// shutdown. It encodes as JSON null and accepts only null.
type Null struct{}

// MarshalJSONTo writes null.
func (Null) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteToken(jsontext.Null)
}

// UnmarshalJSONFrom accepts only null.
func (*Null) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	tok, err := dec.ReadToken()
	if err != nil {
		return err
	}
	if tok.Kind() != 'n' {
		return errors.New("expected null")
	}
	return nil
}
