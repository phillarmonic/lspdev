package snapshot

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// Encode writes the snapshot one way only: every object's members
// sorted by name, indented by two spaces, and a final newline, the same
// form as a scenario's golden JSON. The same interface always gives the
// same bytes.
func Encode(s *Snapshot) ([]byte, error) {
	v, err := Value(s)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(v, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Value is the snapshot as a canonical decoded JSON object.
func Value(s *Snapshot) (any, error) {
	c := *s
	c.SchemaVersion = SchemaVersion
	c.Capabilities = Canonical(c.Capabilities)
	if c.Capabilities == nil {
		c.Capabilities = map[string]any{}
	}
	c.Registrations = append([]Registration{}, s.Registrations...)
	for i := range c.Registrations {
		c.Registrations[i].Options = Canonical(c.Registrations[i].Options)
	}
	sortRegistrations(c.Registrations)
	if c.IncompleteReasons == nil {
		c.IncompleteReasons = []string{}
	}
	c.Incomplete = len(c.IncompleteReasons) > 0
	b, err := json.Marshal(&c)
	if err != nil {
		return nil, err
	}
	var v any
	err = json.Unmarshal(b, &v)
	return v, err
}

// Decode reads a snapshot. A file of another schema version, or one that
// is not a snapshot, is a usage error.
func Decode(b []byte) (*Snapshot, error) {
	var head struct {
		Version *int `json:"schema_version"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return nil, errclass.Usage{Msg: "not a snapshot: " + err.Error()}
	}
	switch {
	case head.Version == nil:
		return nil, errclass.Usage{Msg: "not a snapshot: schema_version is missing"}
	case *head.Version != SchemaVersion:
		return nil, errclass.Usage{Msg: fmt.Sprintf("snapshot schema_version %d is not supported; this lspdev reads %d", *head.Version, SchemaVersion)}
	}
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, errclass.Usage{Msg: "not a snapshot: " + err.Error()}
	}
	if s.Incomplete != (len(s.IncompleteReasons) > 0) {
		return nil, errclass.Usage{Msg: "corrupt snapshot: incomplete and incomplete_reasons disagree"}
	}
	return &s, nil
}

// ReadFile decodes the snapshot at path.
func ReadFile(path string) (*Snapshot, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- a snapshot the user named
	if err != nil {
		return nil, errclass.Usage{Msg: err.Error()}
	}
	s, err := Decode(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// WriteFile writes the snapshot through a temporary file in the same
// directory, renamed into place, so a reader never sees half a file.
func WriteFile(path string, s *Snapshot) error {
	b, err := Encode(s)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".lspdev-snapshot-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		if werr != nil {
			return werr
		}
		return cerr
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}
