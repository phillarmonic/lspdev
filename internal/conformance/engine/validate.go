package engine

import (
	"errors"
	"fmt"
	"strings"

	"github.com/phillarmonic/lspdev/internal/spec"
)

// Validate checks a rule's citation against the requirement catalogs:
// every cited requirement exists, belongs to a version the rule applies
// to, sits under the rule's section, and at least one of them carries the
// rule's severity. Rule family tests call it so no rule cites text the
// specification does not have.
func Validate(m Meta) error {
	var errs []error
	matched := len(m.Requirements) == 0
	for _, id := range m.Requirements {
		version, _, _ := strings.Cut(id, "/")
		if !m.AppliesTo(version) {
			errs = append(errs, fmt.Errorf("%s cites %s but does not apply to %s", m.ID, id, version))
			continue
		}
		c, err := spec.Load(version)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		req, ok := c.Lookup(id)
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("%s cites %s, which is not in the %s catalog", m.ID, id, version))
		case req.Anchor != m.Section:
			errs = append(errs, fmt.Errorf("%s cites %s from section %q, not its own %q", m.ID, id, req.Anchor, m.Section))
		case req.Severity == m.Severity:
			matched = true
		}
	}
	if !matched {
		errs = append(errs, fmt.Errorf("%s is %s, but no cited requirement has that severity", m.ID, m.Severity))
	}
	return errors.Join(errs...)
}
