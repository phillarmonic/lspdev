package spec_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/metamodel/data"
	"github.com/phillarmonic/lspdev/internal/spec"
	"github.com/phillarmonic/lspdev/internal/spec/extract"
)

func TestCatalogsAreNonEmptyWithUniqueIDs(t *testing.T) {
	for _, v := range data.Versions() {
		c, err := spec.Load(v)
		if err != nil {
			t.Fatal(err)
		}
		if c.Version != v || c.Source.Commit != data.UpstreamCommit || len(c.Requirements) == 0 {
			t.Fatalf("%s: version %q commit %q, %d requirements", v, c.Version, c.Source.Commit, len(c.Requirements))
		}
		seen := map[string]bool{}
		for _, r := range c.Requirements {
			if seen[r.ID] {
				t.Errorf("%s: duplicate id %s", v, r.ID)
			}
			seen[r.ID] = true
			if !strings.HasPrefix(r.ID, v+"/"+r.Anchor+"/"+string(r.Keyword)+"-") {
				t.Errorf("%s: id %s does not match anchor %s keyword %s", v, r.ID, r.Anchor, r.Keyword)
			}
			if r.Severity != spec.SeverityOf(r.Keyword) || r.Text == "" || r.File == "" {
				t.Errorf("%s: malformed %+v", v, r)
			}
		}
		if _, ok := c.Lookup(c.Requirements[0].ID); !ok {
			t.Errorf("%s: lookup failed", v)
		}
	}
}

func TestCoreLifecycleRequirementsPresent(t *testing.T) {
	for _, v := range data.Versions() {
		c, err := spec.Load(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{v + "/shutdown/MUST_NOT-001", v + "/exit/SHOULD-001"} {
			if _, ok := c.Lookup(id); !ok {
				t.Errorf("missing %s", id)
			}
		}
	}
}

func TestLoadUnknownVersion(t *testing.T) {
	if _, err := spec.Load("3.19"); err == nil {
		t.Fatal("expected error")
	}
}

func TestSeverityOf(t *testing.T) {
	for kw, want := range map[spec.Keyword]spec.Severity{
		spec.Must: spec.SeverityError, spec.MustNot: spec.SeverityError,
		spec.Should: spec.SeverityWarning, spec.ShouldNot: spec.SeverityWarning,
		spec.May: spec.SeverityInfo,
	} {
		if got := spec.SeverityOf(kw); got != want {
			t.Errorf("%s: %s", kw, got)
		}
	}
}

// TestRegenerationIsByteIdentical rebuilds each catalog from an upstream
// checkout when LSPDEV_SPEC_ROOT points at one.
func TestRegenerationIsByteIdentical(t *testing.T) {
	root := os.Getenv("LSPDEV_SPEC_ROOT")
	if root == "" {
		t.Skip("LSPDEV_SPEC_ROOT not set")
	}
	for _, v := range data.Versions() {
		committed, err := os.ReadFile("requirements/" + v + ".json")
		if err != nil {
			t.Fatal(err)
		}
		cur, err := spec.Load(v)
		if err != nil {
			t.Fatal(err)
		}
		c, err := extract.Build(os.DirFS(root), extract.Options{Version: v, Source: cur.Source})
		if err != nil {
			t.Fatal(err)
		}
		got, err := extract.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, committed) {
			t.Errorf("%s: regenerated catalog differs; run go generate ./internal/spec", v)
		}
	}
}
