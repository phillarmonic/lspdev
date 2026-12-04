package schema

import (
	"regexp"
	"strings"
)

// builtins are the variables every run defines: the workspace root as a
// file URI and as a local path.
var builtins = map[string]bool{"root_uri": true, "root_path": true}

var interpRE = regexp.MustCompile(`\$\{([^}]*)\}`)

// References returns the names of the ${...} references in text, in
// order. "$${" escapes a literal "${".
func References(text string) []string {
	var out []string
	for _, m := range interpRE.FindAllStringSubmatchIndex(text, -1) {
		if m[0] > 0 && text[m[0]-1] == '$' {
			continue
		}
		out = append(out, text[m[2]:m[3]])
	}
	return out
}

// interpolations checks the suite-level strings that run before any case:
// the target and the payloads sent at initialize.
func (v *validator) interpolations() {
	t := v.s.Target
	for i, a := range t.Command {
		v.interp(index("/target/command", i), a, nil)
	}
	for _, k := range sortedKeys(t.Env) {
		v.interp(joinPointer("/target/env", k), t.Env[k], nil)
	}
	v.interp("/target/tcp", t.TCP, nil)
	v.interp("/target/cwd", t.CWD, nil)
	v.interp("/settings", string(v.s.Settings), nil)
	v.interp("/init_options", string(v.s.InitOptions), nil)
	for _, k := range sortedKeys(v.s.Variables) {
		if len(References(v.s.Variables[k])) > 0 {
			v.add(joinPointer("/variables", k), "variables are literal; reference secrets where the value is used")
		}
	}
}

// interp checks every reference in text names a variable, a secret as
// secrets.NAME, a built-in, or, inside a case, a value an earlier step
// captured.
func (v *validator) interp(p, text string, cs *caseScope) {
	for _, name := range References(text) {
		if secret, ok := strings.CutPrefix(name, "secrets."); ok {
			if _, known := v.s.Secrets[secret]; !known {
				v.add(p, "${%s} names no secret", name)
			}
			continue
		}
		_, isVar := v.s.Variables[name]
		captured := false
		if cs != nil {
			_, captured = cs.captured[name]
		}
		if !isVar && !captured && !builtins[name] {
			v.add(p, "${%s} is not a variable, secret, built-in, or earlier capture", name)
		}
	}
}
