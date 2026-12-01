package coverage_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	_ "github.com/phillarmonic/lspdev/internal/conformance/rules/all"
	"github.com/phillarmonic/lspdev/internal/coverage"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

const baselinePath = "../../testdata/coverage/baseline.json"

func compute(t *testing.T, rules []engine.Meta) *coverage.Report {
	t.Helper()
	r, err := coverage.Compute(rules, engine.Versions)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTalliesAndRules(t *testing.T) {
	r := compute(t, engine.Default.Metas(""))
	if len(r.Versions) != 2 {
		t.Fatalf("%d versions", len(r.Versions))
	}
	for _, v := range r.Versions {
		levels := []string{}
		for _, tl := range v.Tallies {
			levels = append(levels, tl.Level)
			if tl.Covered > tl.Total {
				t.Errorf("%s %s: %d of %d", v.Version, tl.Level, tl.Covered, tl.Total)
			}
		}
		if !slices.Equal(levels, coverage.Levels) {
			t.Errorf("%s levels %v", v.Version, levels)
		}
		i := slices.IndexFunc(v.Requirements, func(req coverage.Requirement) bool { return req.ID == v.Version+"/requestMessage/MUST-001" })
		if i < 0 || !slices.Equal(v.Requirements[i].Rules, []string{"LSP-BASE-003", "LSP-BASE-009"}) {
			t.Errorf("%s requestMessage/MUST-001: %+v", v.Version, v.Requirements)
		}
	}
}

// The committed baseline must be exactly what the rules cover today, so
// a gain is recorded in the same change that makes it.
func TestBaselineIsCurrent(t *testing.T) {
	base, err := coverage.ReadBaseline(baselinePath)
	if err != nil {
		t.Fatal(err)
	}
	c := compute(t, engine.Default.Metas("")).Compare(base)
	if len(c.Lost)+len(c.Gained) > 0 {
		t.Fatalf("baseline is stale: %+v; run lspdev coverage --write-baseline %s", c, filepath.Base(baselinePath))
	}
}

func TestRemovingARuleIsARegression(t *testing.T) {
	base, err := coverage.ReadBaseline(baselinePath)
	if err != nil {
		t.Fatal(err)
	}
	rules := slices.DeleteFunc(engine.Default.Metas(""), func(m engine.Meta) bool { return m.ID == "LSP-SEM-010" })
	c := compute(t, rules).Compare(base)
	want := []string{"3.17/textDocument_foldingRange/MUST-001", "3.17/textDocument_foldingRange/MUST-002", "3.18/textDocument_foldingRange/MUST-001", "3.18/textDocument_foldingRange/MUST-002"}
	if !slices.Equal(c.Lost, want) || errclass.ExitCode(c.Err()) != errclass.ExitAssertion {
		t.Fatalf("lost %v, err %v", c.Lost, c.Err())
	}
}

func TestWriteReadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "b.json")
	b := coverage.Baseline{"3.17": {"3.17/x/MUST-001"}}
	if err := b.Write(p); err != nil {
		t.Fatal(err)
	}
	got, err := coverage.ReadBaseline(p)
	if err != nil || !slices.Equal(got["3.17"], b["3.17"]) {
		t.Fatalf("%v %v", got, err)
	}
}
