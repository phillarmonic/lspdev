package schema

import (
	"fmt"
	"net"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/phillarmonic/lspdev/internal/clientprofile"
)

// SpecVersions are the LSP versions a suite may name, besides "all".
var SpecVersions = []string{"3.17", "3.18"}

var (
	identRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	ruleRE  = regexp.MustCompile(`^LSP-[A-Z]+-[0-9]{3}$`)
)

var failOnValues = []string{"error", "warning", "info", "never"}

// validate checks what the walk cannot: required fields, one-of choices,
// names, durations, references between parts of the suite, and markers.
func validate(s *Suite) []Issue {
	v := &validator{s: s, docs: newDocs(s)}
	v.suite()
	v.issues = append(v.issues, v.docs.issues...)
	return v.issues
}

type validator struct {
	s      *Suite
	docs   *docs
	issues []Issue
}

func (v *validator) add(path, format string, args ...any) {
	v.issues = append(v.issues, Issue{Path: path, Message: fmt.Sprintf(format, args...)})
}

func (v *validator) suite() {
	s := v.s
	switch {
	case s.SchemaVersion == 0:
		v.add("/schema_version", "required; this lspdev reads version %d", SchemaVersion)
	case s.SchemaVersion > SchemaVersion:
		v.add("/schema_version", "version %d is newer than this lspdev reads (%d); upgrade lspdev", s.SchemaVersion, SchemaVersion)
	case s.SchemaVersion != SchemaVersion:
		v.add("/schema_version", "version %d is not supported; this lspdev reads version %d", s.SchemaVersion, SchemaVersion)
	}
	if strings.TrimSpace(s.Name) == "" {
		v.add("/name", "required")
	}
	v.oneOfList("/spec", s.Spec, SpecVersions)
	v.oneOfList("/client_profiles", s.ClientProfiles, clientprofile.Names())
	v.target()
	v.workspace()
	v.duration("/defaults/timeout", s.Defaults.Timeout)
	v.duration("/defaults/settle", s.Defaults.Settle)
	if s.Conformance.FailOn != "" && !slices.Contains(failOnValues, s.Conformance.FailOn) {
		v.add("/conformance/fail_on", "must be error, warning, info, or never")
	}
	for i, r := range s.Conformance.Allow {
		if !ruleRE.MatchString(r) {
			v.add(index("/conformance/allow", i), "%q is not a rule ID such as LSP-SEM-002; lspdev rules lists them", r)
		}
	}
	if len(s.Settings) > 0 && s.Settings.Kind() != '{' {
		v.add("/settings", "must be an object")
	}
	v.names()
	v.interpolations()
	if len(s.Cases) == 0 {
		v.add("/cases", "at least one case is required")
	}
	seen := map[string]int{}
	for i, c := range s.Cases {
		v.kase(i, c, seen)
	}
}

// oneOfList checks each entry is known or "all", once.
func (v *validator) oneOfList(p string, list, known []string) {
	seen := map[string]bool{}
	for i, x := range list {
		switch {
		case x != "all" && !slices.Contains(known, x):
			v.add(index(p, i), "%q is not one of %s, or all", x, strings.Join(known, ", "))
		case seen[x]:
			v.add(index(p, i), "%q is listed twice", x)
		}
		seen[x] = true
	}
}

func (v *validator) target() {
	t := v.s.Target
	n := 0
	for _, set := range []bool{t.Profile != "", len(t.Command) > 0, t.TCP != ""} {
		if set {
			n++
		}
	}
	if n != 1 {
		v.add("/target", "exactly one of profile, command, or tcp is required")
	}
	for i, a := range t.Command {
		if strings.TrimSpace(a) == "" {
			v.add(index("/target/command", i), "argv entries must not be empty")
		}
	}
	if t.TCP != "" {
		if _, port, err := net.SplitHostPort(t.TCP); err != nil || port == "" {
			v.add("/target/tcp", "must be host:port")
		}
	}
	if len(t.Command) == 0 {
		if t.CWD != "" {
			v.add("/target/cwd", "only applies to command")
		}
		if len(t.Env) > 0 {
			v.add("/target/env", "only applies to command")
		}
	}
}

func (v *validator) workspace() {
	m := v.s.Markers
	if (m.Open == "") != (m.Close == "") {
		v.add("/markers", "set both open and close, or neither")
	}
	for _, name := range sortedKeys(v.s.Workspace.Files) {
		if !cleanRelative(name) {
			v.add(joinPointer("/workspace/files", name), "must be a relative path inside the workspace, with / separators")
		}
	}
	if d := v.s.Workspace.Dir; d != "" && v.s.Dir != "" && !v.docs.dirOK {
		v.add("/workspace/dir", "%s is not a directory", d)
	}
}

// cleanRelative reports a slash-separated path that stays inside its root.
func cleanRelative(p string) bool {
	return p != "" && !strings.Contains(p, `\`) && !path.IsAbs(p) && path.Clean(p) == p && p != "." &&
		p != ".." && !strings.HasPrefix(p, "../")
}

func (v *validator) names() {
	for _, k := range sortedKeys(v.s.Variables) {
		if !identRE.MatchString(k) {
			v.add(joinPointer("/variables", k), "name must be an identifier: a letter or _, then letters, digits, or _")
		}
		if _, dup := v.s.Secrets[k]; dup {
			v.add(joinPointer("/variables", k), "is also a secret name")
		}
	}
	for _, k := range sortedKeys(v.s.Secrets) {
		p := joinPointer("/secrets", k)
		if !identRE.MatchString(k) {
			v.add(p, "name must be an identifier: a letter or _, then letters, digits, or _")
		}
		if strings.TrimSpace(v.s.Secrets[k].FromEnv) == "" {
			v.add(p+"/from_env", "required: the environment variable that holds the secret")
		}
	}
}

func (v *validator) duration(p, d string) {
	if d == "" {
		return
	}
	if x, err := time.ParseDuration(d); err != nil || x <= 0 {
		v.add(p, "must be a positive duration such as 500ms or 10s")
	}
}

func (v *validator) kase(i int, c Case, seen map[string]int) {
	base := index("/cases", i)
	switch prev, dup := seen[c.Name]; {
	case strings.TrimSpace(c.Name) == "":
		v.add(base+"/name", "required")
	case dup:
		v.add(base+"/name", "duplicate case name %q (also /cases/%d)", c.Name, prev)
	default:
		seen[c.Name] = i
	}
	v.duration(base+"/timeout", c.Timeout)
	if len(c.Steps) == 0 {
		v.add(base+"/steps", "at least one step is required")
	}
	cs := &caseScope{captured: map[string]string{}, ids: map[string]int{}, state: v.docs.start()}
	for j := range c.Steps {
		v.step(index(base+"/steps", j), &c.Steps[j], cs)
	}
}
