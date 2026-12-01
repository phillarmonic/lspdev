package all_test

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/coverage"
	"github.com/phillarmonic/lspdev/internal/testkit"
)

// evidence is what the rule family sources and tests say about each rule.
type evidence struct {
	// family maps a rule ID to the package directory that defines it.
	family map[string]string
	// faults maps a rule ID to the lab faults a test pairs it with.
	faults map[string][]string
	// negative holds the family directories with a test that expects a
	// clean session to break no rule.
	negative map[string]bool
}

// audit returns one problem for every rule that lacks a lab fault, a
// positive test pairing it with that fault, a negative test in its family,
// a valid citation, or an entry in the coverage baseline for each
// requirement it cites.
func audit(metas []engine.Meta, ev evidence, known map[string]bool, base coverage.Baseline) []string {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	for _, m := range metas {
		if err := engine.Validate(m); err != nil {
			add("%s: invalid citation: %v", m.ID, err)
		}
		if !anchorRE.MatchString(m.Section) {
			add("%s: section %q is not a specification anchor", m.ID, m.Section)
		}
		dir, ok := ev.family[m.ID]
		if !ok {
			add("%s: no rule family source names it", m.ID)
		} else if !ev.negative[dir] {
			add("%s: family %s has no negative test calling conftest.ExpectNone", m.ID, dir)
		}
		mapped := ev.faults[m.ID]
		if len(mapped) == 0 {
			add("%s: no test pairs it with a lab fault", m.ID)
		}
		for _, f := range mapped {
			if !known[f] {
				add("%s: test names lab fault %q, which the lab server does not have", m.ID, f)
			}
		}
		for _, id := range m.Requirements {
			version, _, _ := strings.Cut(id, "/")
			if !slices.Contains(base[version], id) {
				add("%s: cites %s, which the coverage baseline does not account for", m.ID, id)
			}
		}
	}
	return problems
}

var (
	anchorRE = regexp.MustCompile(`^[A-Za-z$][A-Za-z0-9_$]*$`)
	ruleRE   = regexp.MustCompile(`^LSP-[A-Z]+-[0-9]{3}$`)
	faultRE  = regexp.MustCompile(`^[a-z]+\.[a-z0-9-]+$`)
)

// gather parses the rule family packages under root. A positive test is a
// composite literal holding both a rule ID and a fault name, such as a row
// of a TestFaults table; a test function with no such row pairs every rule
// ID it names with every fault it names.
func gather(t *testing.T, root string) evidence {
	t.Helper()
	ev := evidence{family: map[string]string{}, faults: map[string][]string{}, negative: map[string]bool{}}
	pair := func(rules, faults []string) {
		for _, r := range rules {
			for _, f := range faults {
				if !slices.Contains(ev.faults[r], f) {
					ev.faults[r] = append(ev.faults[r], f)
				}
			}
		}
	}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		dir := filepath.Base(filepath.Dir(path))
		if !strings.HasSuffix(path, "_test.go") {
			if dir == "all" {
				return nil
			}
			for _, id := range literals(f, ruleRE) {
				ev.family[id] = dir
			}
			return nil
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			if callsExpectNone(fn) {
				ev.negative[dir] = true
			}
			rows := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok {
					return true
				}
				rules, faults := literals(lit, ruleRE), literals(lit, faultRE)
				if len(rules) > 0 && len(faults) > 0 && len(rules)*len(faults) == 1 {
					rows = true
					pair(rules, faults)
				}
				return true
			})
			if !rows {
				pair(literals(fn.Body, ruleRE), literals(fn.Body, faultRE))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

// literals returns the distinct string literals under n that match re.
func literals(n ast.Node, re *regexp.Regexp) []string {
	var out []string
	ast.Inspect(n, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s, err := strconv.Unquote(lit.Value); err == nil && re.MatchString(s) && !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		return true
	})
	return out
}

func callsExpectNone(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "ExpectNone" {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "conftest" {
				found = true
			}
		}
		return !found
	})
	return found
}

// labFaults asks the lab server for every fault it can inject.
func labFaults(t *testing.T) map[string]bool {
	t.Helper()
	out, err := exec.Command(testkit.LabLSP(t), "--list-faults").Output()
	if err != nil {
		t.Fatalf("list lab faults: %v", err)
	}
	known := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		if name, _, ok := strings.Cut(sc.Text(), "\t"); ok {
			known[name] = true
		}
	}
	if len(known) == 0 {
		t.Fatal("the lab server listed no faults")
	}
	return known
}

// Every registered rule is backed by a lab fault, a positive test that
// pairs the two, a negative test in its family, a valid citation, and the
// coverage baseline.
func TestEveryRuleIsTestedAndCited(t *testing.T) {
	root := testkit.ModuleRoot()
	base, err := coverage.ReadBaseline(filepath.Join(root, "testdata", "coverage", "baseline.json"))
	if err != nil {
		t.Fatal(err)
	}
	metas := engine.Default.Metas("")
	ev := gather(t, filepath.Join(root, "internal", "conformance", "rules"))
	known := labFaults(t)
	for _, p := range audit(metas, ev, known, base) {
		t.Error(p)
	}
	for id := range ev.family {
		if !slices.ContainsFunc(metas, func(m engine.Meta) bool { return m.ID == id }) {
			t.Errorf("%s is named by a rule family but not registered", id)
		}
	}

	// The audit must notice a rule losing its fault mapping, its negative
	// test, or its baseline entry.
	m := metas[0]
	t.Run("detects a removed fault mapping", func(t *testing.T) {
		broken := ev
		broken.faults = maps.Clone(ev.faults)
		delete(broken.faults, m.ID)
		if !slices.Contains(audit(metas, broken, known, base), m.ID+": no test pairs it with a lab fault") {
			t.Fatalf("removing %s's fault mapping went unnoticed", m.ID)
		}
	})
	t.Run("detects an unknown fault", func(t *testing.T) {
		if len(audit(metas, ev, map[string]bool{}, base)) < len(metas) {
			t.Fatal("faults the lab server lacks went unnoticed")
		}
	})
	t.Run("detects a missing negative test", func(t *testing.T) {
		broken := ev
		broken.negative = map[string]bool{}
		if len(audit(metas, broken, known, base)) < len(metas) {
			t.Fatal("missing negative tests went unnoticed")
		}
	})
	t.Run("detects an unaccounted requirement", func(t *testing.T) {
		i := slices.IndexFunc(metas, func(m engine.Meta) bool { return len(m.Requirements) > 0 })
		if len(audit(metas[i:i+1], ev, known, coverage.Baseline{})) == 0 {
			t.Fatalf("%s's requirements are missing from an empty baseline, unnoticed", metas[i].ID)
		}
	})
}

// With LSPDEV_SPEC_ROOT pointing at a language-server-protocol checkout,
// every rule section must be a heading anchor in each version's text,
// including the message sections it pulls in from _includes.
func TestEveryRuleSectionIsASpecAnchor(t *testing.T) {
	root := os.Getenv("LSPDEV_SPEC_ROOT")
	if root == "" {
		t.Skip("LSPDEV_SPEC_ROOT is not set")
	}
	for _, v := range engine.Versions {
		anchors := map[string]bool{}
		// The text lives under _specifications/lsp/<version>, and the
		// message sections it includes under _includes/**/<version>.
		inVersion := func(path string) bool {
			rel, _ := filepath.Rel(root, path)
			parts := strings.Split(filepath.ToSlash(rel), "/")
			if parts[0] == "_specifications" {
				return len(parts) > 2 && parts[1] == "lsp" && parts[2] == v
			}
			return parts[0] == "_includes" && slices.Contains(parts, v)
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && strings.HasPrefix(d.Name(), ".") && path != root {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".md") || !inVersion(path) {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range anchorNameRE.FindAllSubmatch(b, -1) {
				anchors[string(m[1])] = true
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range engine.Default.Metas(v) {
			if !anchors[m.Section] {
				t.Errorf("%s: section %q is not an anchor in the %s specification", m.ID, m.Section, v)
			}
		}
	}
}

var anchorNameRE = regexp.MustCompile(`name="([^"]+)"`)
