// Package capability holds the capability-consistency rules: a server
// keeps the promises its initialize result made, and uses only the client
// features the client's capabilities offered.
package capability

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"strings"
	"sync"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/metamodel"
)

var both = []string{"3.17", "3.18"}

func reqs(id string) []string { return []string{"3.17/" + id, "3.18/" + id} }

func init() {
	for _, f := range []engine.Factory{
		func() engine.Rule { return advertisedAnswers{} },
		func() engine.Rule { return clientFeatures{} },
		func() engine.Rule { return dynamicRegistration{} },
		func() engine.Rule { return snippets{} },
		func() engine.Rule { return hoverFormat{} },
		func() engine.Rule { return positionEncoding{} },
		func() engine.Rule { return tokenLegend{} },
		func() engine.Rule { return listedCommands{} },
	} {
		engine.Default.Register(f)
	}
}

// gate is the capability pair the metaModel records for a method: the
// server capability that advertises it and the client capability that
// lets the other side use it, as dotted paths.
type gate struct{ server, client string }

var (
	gatesOnce sync.Once
	gates     map[string]gate
)

// gateOf returns the capabilities that gate method. They come from the
// 3.18 metaModel, the first to record them, and apply to 3.17 too: no
// 3.17 method changed its gate in 3.18.
func gateOf(method string) gate {
	gatesOnce.Do(func() {
		m, err := metamodel.Load("3.18")
		if err != nil {
			panic(err) // embedded; cannot fail
		}
		gates = map[string]gate{}
		for _, r := range m.Requests {
			gates[r.Method] = gate{r.ServerCapability, r.ClientCapability}
		}
		for _, n := range m.Notifications {
			gates[n.Method] = gate{n.ServerCapability, n.ClientCapability}
		}
	})
	return gates[method]
}

// lookup follows a dotted path into a capabilities object.
func lookup(caps jsontext.Value, path string) (any, bool) {
	var v any
	if caps == nil || json.Unmarshal(caps, &v) != nil {
		return nil, false
	}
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

// enabled reports whether a capability is present and not false or null.
// A missing property is the absence of the capability.
func enabled(caps jsontext.Value, path string) bool {
	v, ok := lookup(caps, path)
	return ok && v != nil && v != false
}

// stringList returns the string members of a capability that is a list.
func stringList(caps jsontext.Value, path string) []string {
	v, _ := lookup(caps, path)
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s, ok := s.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// decode reads a message member into T, reporting false when it does not
// fit; shape rules report members that do not fit their type.
func decode[T any](raw jsontext.Value) (T, bool) {
	var v T
	err := json.Unmarshal(raw, &v)
	return v, err == nil
}
