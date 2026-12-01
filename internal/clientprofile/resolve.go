package clientprofile

import (
	"encoding/json/jsontext"
	"fmt"
	"strings"

	"github.com/phillarmonic/lspdev/internal/shape"
)

// InvalidError reports capabilities that do not fit ClientCapabilities
// after overrides were merged.
type InvalidError struct {
	Cell       Cell
	Violations []shape.Violation
}

func (e *InvalidError) Error() string {
	lines := make([]string, len(e.Violations))
	for i, v := range e.Violations {
		lines[i] = "  " + v.String()
	}
	return fmt.Sprintf("client capabilities for %s do not match LSP %s ClientCapabilities:\n%s",
		e.Cell.Profile, e.Cell.Spec, strings.Join(lines, "\n"))
}

// Resolve returns the capabilities to send for a cell: the profile
// trimmed to the cell's spec, with overrides merged on top as JSON merge
// patches. The result must still be a valid ClientCapabilities for that
// spec; otherwise the error is an *InvalidError. Unknown properties an
// override adds are kept, so a server can be probed with proposed fields.
func Resolve(c Cell, overrides ...jsontext.Value) (jsontext.Value, error) {
	p, err := Get(c.Profile)
	if err != nil {
		return nil, err
	}
	t, err := p.For(c.Spec)
	if err != nil {
		return nil, err
	}
	caps, err := Merge(t.Capabilities, overrides...)
	if err != nil {
		return nil, err
	}
	s, err := schemaFor(c.Spec)
	if err != nil {
		return nil, err
	}
	vs, err := s.validator.ValidateNamed(caps, clientCapabilities)
	if err != nil {
		return nil, err
	}
	if errs := shape.Errors(vs); len(errs) > 0 {
		return nil, &InvalidError{Cell: c, Violations: errs}
	}
	return caps, nil
}
