package process

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// mergeEnv returns the child environment, sorted so it is reproducible.
func mergeEnv(spec Spec) []string {
	values := make(map[string]string)
	if !spec.ClearEnv {
		for _, pair := range os.Environ() {
			if key, val, ok := strings.Cut(pair, "="); ok && key != "" {
				values[key] = val
			}
		}
	}
	maps.Copy(values, spec.Env)
	out := make([]string, 0, len(values))
	for _, key := range slices.Sorted(maps.Keys(values)) {
		out = append(out, key+"="+values[key])
	}
	return out
}

// resolveArgv validates argv and resolves a bare command through PATH.
func resolveArgv(spec Spec) ([]string, error) {
	if len(spec.Argv) == 0 || strings.TrimSpace(spec.Argv[0]) == "" {
		return nil, errors.New("server argv is empty")
	}
	argv := slices.Clone(spec.Argv)
	if strings.ContainsAny(argv[0], `/\`) {
		return argv, nil
	}
	lookPath := spec.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	resolved, err := lookPath(argv[0])
	if err != nil {
		return nil, err
	}
	argv[0] = resolved
	return argv, nil
}
