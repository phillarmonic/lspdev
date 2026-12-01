package engine_test

import (
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
)

func TestValidate(t *testing.T) {
	good := engine.Meta{
		ID: "LSP-LIFE-900", Severity: engine.SeverityError, Versions: engine.Versions, Section: "shutdown",
		Requirements: []string{"3.17/shutdown/MUST_NOT-001", "3.18/shutdown/MUST_NOT-001"},
	}
	if err := engine.Validate(good); err != nil {
		t.Fatal(err)
	}
	tests := map[string]func(m *engine.Meta){
		"not in the 3.17 catalog":           func(m *engine.Meta) { m.Requirements = []string{"3.17/shutdown/MUST-999"} },
		"does not apply to 3.18":            func(m *engine.Meta) { m.Versions = []string{"3.17"} },
		`not its own "initialize"`:          func(m *engine.Meta) { m.Section = "initialize" },
		"no cited requirement has that sev": func(m *engine.Meta) { m.Severity = engine.SeverityWarning },
	}
	for want, mutate := range tests {
		m := good
		mutate(&m)
		if err := engine.Validate(m); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v", want, err)
		}
	}
}
