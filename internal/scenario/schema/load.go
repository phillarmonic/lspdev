package schema

import (
	"bytes"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"go.yaml.in/yaml/v3"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

// LoadFile reads a suite from a YAML or JSON file and validates it,
// including the parts that need the file system: workspace.dir must exist,
// and the documents steps name there are parsed for markers. It does not
// start a server.
func LoadFile(path string) (*Suite, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- the user names the suite file
	if err != nil {
		return nil, errclass.Usage{Err: err, Msg: "read scenario"}
	}
	return load(data, filepath.ToSlash(path), filepath.Dir(path))
}

// Load parses and validates a suite from bytes. source names it in errors.
// Without a directory to resolve against, workspace.dir is not read: only
// inline documents are checked for markers.
func Load(data []byte, source string) (*Suite, error) {
	return load(data, source, "")
}

func load(data []byte, source, dir string) (*Suite, error) {
	if source == "" {
		source = "scenario"
	}
	fail := func(issues ...Issue) error { return &Error{File: source, Issues: sortIssues(issues)} }
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, fail(Issue{Path: "/", Message: "document is empty"})
	}
	tree, err := decodeTree(data)
	if err != nil {
		return nil, fail(Issue{Path: "/", Message: "parse: " + err.Error()})
	}
	if isSnapshotTree(tree) {
		return nil, fail(Issue{Path: "/", Message: "this is a server snapshot, not a scenario suite; compare it with lspdev diff, or move it out of the suite directory"})
	}
	var issues []Issue
	walk("", tree, reflect.TypeFor[Suite](), &issues)
	if len(issues) > 0 {
		// The typed decode would stop at the first of these; the walk has
		// already said everything useful.
		return nil, fail(issues...)
	}
	raw, err := json.Marshal(tree)
	if err != nil {
		return nil, errclass.Internal{Err: err}
	}
	s := &Suite{Dir: dir}
	if err := json.Unmarshal(raw, s); err != nil {
		return nil, fail(Issue{Path: "/", Message: err.Error()})
	}
	if issues := validate(s); len(issues) > 0 {
		return nil, fail(issues...)
	}
	return s, nil
}

// IsSnapshot reports a document in the shape lspdev snapshot writes: a
// server's interface. A suite directory may hold one beside its suites, so
// lspdev test skips it rather than reading it as a suite.
func IsSnapshot(data []byte) bool {
	tree, err := decodeTree(data)
	return err == nil && isSnapshotTree(tree)
}

// isSnapshotTree reports a decoded document that holds a snapshot's
// capabilities and none of the keys that make a document a suite. Both
// carry schema_version, so the capabilities key is what tells them apart.
func isSnapshotTree(tree any) bool {
	obj, ok := tree.(map[string]any)
	if !ok {
		return false
	}
	_, capabilities := obj["capabilities"]
	_, cases := obj["cases"]
	_, target := obj["target"]
	return capabilities && !cases && !target
}

var errEmpty = errors.New("document is empty")

// decodeTree reads JSON when the document starts with { or [, YAML
// otherwise, into plain maps, slices, strings, float64s, and bools. YAML
// rejects duplicate keys.
func decodeTree(data []byte) (any, error) {
	var v any
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, errEmpty
	}
	if data[0] == '{' || data[0] == '[' {
		err := json.Unmarshal(data, &v)
		return v, err
	}
	if err := yaml.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	return normalizeYAML(v)
}

// normalizeYAML turns YAML's values into the JSON data model: string keys
// only, and every number a float64, as JSON decodes them.
func normalizeYAML(v any) (any, error) {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			n, err := normalizeYAML(val)
			if err != nil {
				return nil, err
			}
			t[k] = n
		}
		return t, nil
	case map[any]any:
		return nil, errors.New("mapping keys must be strings")
	case []any:
		for i, val := range t {
			n, err := normalizeYAML(val)
			if err != nil {
				return nil, err
			}
			t[i] = n
		}
		return t, nil
	case int:
		return float64(t), nil
	case int64:
		return float64(t), nil
	case uint64:
		return float64(t), nil
	case float64, string, bool, nil:
		return t, nil
	}
	return nil, fmt.Errorf("unsupported YAML value %T (timestamps and binary must be quoted strings)", v)
}
