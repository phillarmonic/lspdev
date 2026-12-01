package all_test

import (
	"testing"

	"github.com/phillarmonic/lspdev/internal/conformance/conftest"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all"
)

// Every registered rule must cite requirements that exist, under its own
// section, with its own severity.
func TestEveryRuleCitesTheSpecification(t *testing.T) {
	for _, m := range engine.Default.Metas("") {
		if err := engine.Validate(m); err != nil {
			t.Error(err)
		}
		if m.Title == "" {
			t.Errorf("%s has no title", m.ID)
		}
	}
}

// A well-behaved session breaks no rule, with every family loaded.
func TestCleanLabBreaksNoRule(t *testing.T) {
	for _, v := range engine.Versions {
		t.Run(v, func(t *testing.T) {
			conftest.ExpectNone(t, conftest.Start(t, v).Clean())
		})
		t.Run(v+"/full", func(t *testing.T) {
			conftest.ExpectNone(t, conftest.Start(t, v).Full())
		})
	}
}
