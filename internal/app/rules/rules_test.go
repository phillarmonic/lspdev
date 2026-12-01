package rules_test

import (
	"bytes"
	"testing"

	"github.com/phillarmonic/lspdev/internal/app/rules"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/errclass"
)

type stub struct{ m engine.Meta }

func (s stub) Meta() engine.Meta       { return s.m }
func (stub) Check(*engine.Observation) {}
func reg(metas ...engine.Meta) *engine.Registry {
	r := engine.NewRegistry()
	for _, m := range metas {
		r.Register(func() engine.Rule { return stub{m} })
	}
	return r
}

var (
	both = engine.Meta{
		ID: "LSP-LIFE-900", Title: "No requests after shutdown", Severity: engine.SeverityError, Versions: engine.Versions, Section: "shutdown",
		Requirements: []string{"3.17/shutdown/MUST_NOT-001", "3.18/shutdown/MUST_NOT-001"},
	}
	only318 = engine.Meta{ID: "LSP-NEW-900", Title: "New in 3.18", Severity: engine.SeverityWarning, Versions: []string{"3.18"}, Section: "x"}
)

func TestListFiltersByVersion(t *testing.T) {
	r := reg(both, only318)
	l, err := rules.List(r, "3.17")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Rules) != 1 || l.Rules[0].ID != "LSP-LIFE-900" || len(l.Rules[0].Requirements) != 1 ||
		l.Rules[0].Citation != "https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#shutdown" {
		t.Fatalf("3.17 = %+v", l.Rules)
	}
	if l, _ = rules.List(r, rules.All); len(l.Rules) != 2 || l.Rules[1].Citation[len(l.Rules[1].Citation)-len("3.18/specification/#x"):] != "3.18/specification/#x" {
		t.Fatalf("all = %+v", l.Rules)
	}
	if _, err = rules.List(r, "3.16"); errclass.ExitCode(err) != errclass.ExitUsage {
		t.Fatalf("3.16: %v", err)
	}
}

func TestHuman(t *testing.T) {
	l, _ := rules.List(reg(both), "3.18")
	var b bytes.Buffer
	if err := rules.Human(&b, l); err != nil {
		t.Fatal(err)
	}
	want := "LSP-LIFE-900  error    3.17 3.18  No requests after shutdown\n" +
		"  https://microsoft.github.io/language-server-protocol/specifications/lsp/3.18/specification/#shutdown\n" +
		"  3.18/shutdown/MUST_NOT-001\n"
	if b.String() != want {
		t.Fatalf("got:\n%s", b.String())
	}
	b.Reset()
	l, _ = rules.List(reg(), "3.17")
	if _ = rules.Human(&b, l); b.String() != "no conformance rules for LSP 3.17\n" {
		t.Fatalf("empty: %q", b.String())
	}
}
