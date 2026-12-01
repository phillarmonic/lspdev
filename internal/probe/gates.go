package probe

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"strconv"
	"strings"

	"github.com/phillarmonic/lspdev/internal/metamodel"
)

// gate is a client-to-server method and the server capability that
// advertises it.
type gate struct {
	method, capability string
}

// gates lists the capability-gated client-to-server methods of version,
// in metaModel order. The capability paths come from the 3.18 metaModel,
// the first to record them; no method changed its gate in 3.18.
func gates(version string) ([]gate, error) {
	newest, err := metamodel.Load("3.18")
	if err != nil {
		return nil, err
	}
	m, err := metamodel.Load(version)
	if err != nil {
		return nil, fmt.Errorf("LSP version %q: %w", version, err)
	}
	// The 3.17 metaModel also lists methods proposed for 3.18; a method
	// exists in version only when it is not newer.
	exists := map[string]bool{}
	for _, r := range m.Requests {
		exists[r.Method] = !newer(r.Since, version)
	}
	for _, n := range m.Notifications {
		exists[n.Method] = !newer(n.Since, version)
	}
	var out []gate
	add := func(method, capability string, dir metamodel.Direction) {
		if capability != "" && dir != metamodel.ServerToClient && exists[method] {
			out = append(out, gate{method, capability})
		}
	}
	for _, r := range newest.Requests {
		add(r.Method, r.ServerCapability, r.MessageDirection)
	}
	for _, n := range newest.Notifications {
		add(n.Method, n.ServerCapability, n.MessageDirection)
	}
	return out, nil
}

// newer reports whether since, such as "3.18.0", names a version later
// than version, such as "3.17". An empty since is never newer.
func newer(since, version string) bool {
	major, minor, ok := majorMinor(since)
	vMajor, vMinor, vok := majorMinor(version)
	return ok && vok && (major > vMajor || major == vMajor && minor > vMinor)
}

func majorMinor(v string) (major, minor int, ok bool) {
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return 0, 0, false
	}
	var err1, err2 error
	major, err1 = strconv.Atoi(parts[0])
	minor, err2 = strconv.Atoi(parts[1])
	return major, minor, err1 == nil && err2 == nil
}

// capabilities is a decoded ServerCapabilities object.
type capabilities map[string]any

func decodeCapabilities(raw jsontext.Value) capabilities {
	var c capabilities
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &c) // shape rules judge a malformed object
	}
	return c
}

// lookup follows a dotted path.
func (c capabilities) lookup(path string) (any, bool) {
	var v any = map[string]any(c)
	for seg := range strings.SplitSeq(path, ".") {
		obj, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = obj[seg]; !ok {
			return nil, false
		}
	}
	return v, true
}

// enabled reports whether the capability at path is present and not
// false or null. A textDocumentSync given as a bare TextDocumentSyncKind
// implies open and close notifications and changes unless it is None, and
// nothing else.
func (c capabilities) enabled(path string) bool {
	if kind, ok := c["textDocumentSync"].(float64); ok && strings.HasPrefix(path, "textDocumentSync") {
		return kind > 0 && (path == "textDocumentSync" || path == "textDocumentSync.openClose")
	}
	v, ok := c.lookup(path)
	return ok && v != nil && v != false
}

// strings returns the string members of a list capability.
func (c capabilities) strings(path string) []string {
	v, _ := c.lookup(path)
	list, _ := v.([]any)
	var out []string
	for _, s := range list {
		if s, ok := s.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// str returns a string capability.
func (c capabilities) str(path string) string {
	v, _ := c.lookup(path)
	s, _ := v.(string)
	return s
}
