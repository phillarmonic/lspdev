// Package shape holds the message-shape rules: every message, in both
// directions, is judged against the metaModel of the session's LSP
// version, from the method name and its direction down to each member of
// its params, result, and error data.
package shape

import (
	"strings"
	"sync"

	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/metamodel"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp317"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
	"github.com/phillarmonic/lspdev/internal/shape"
)

var both = []string{"3.17", "3.18"}

func init() {
	for _, f := range []engine.Factory{
		func() engine.Rule { return unknownMethod{} },
		func() engine.Rule { return direction{} },
		func() engine.Rule { return params{} },
		func() engine.Rule { return result{} },
		func() engine.Rule { return errorData{} },
		func() engine.Rule { return unknownMembers{} },
	} {
		engine.Default.Register(f)
	}
}

// methods returns the generated method table for version.
func methods(version string) *protocol.MethodTable {
	if version == "3.17" {
		return lsp317.Methods
	}
	return lsp318.Methods
}

// lookup finds the method a message names. ok is false for a method the
// version does not define, and for $/ methods it does not define, which
// the receiver is free to ignore.
func lookup(o *engine.Observation, method string) (protocol.Method, bool) {
	return methods(o.Session.Version).Lookup(method)
}

func isDollar(method string) bool { return strings.HasPrefix(method, "$/") }

type validatorKey struct {
	version string
	strict  bool
}

var (
	validatorsMu sync.Mutex
	validators   = map[validatorKey]*shape.Validator{}
)

// validator returns the shared validator for a session. In strict mode
// unknown members are errors, so they surface through the error rules
// instead of LSP-SHAPE-006.
func validator(s *engine.Session) *shape.Validator {
	key := validatorKey{s.Version, s.Strict}
	validatorsMu.Lock()
	defer validatorsMu.Unlock()
	if v, ok := validators[key]; ok {
		return v
	}
	m, err := metamodel.Load(s.Version)
	if err != nil {
		// The engine accepts only versions whose metaModel is embedded.
		panic(err)
	}
	v := shape.New(m, shape.Options{Strict: s.Strict})
	validators[key] = v
	return v
}

// report files each violation of the wanted severity under base, the JSON
// pointer of the validated member within the message.
func report(o *engine.Observation, base string, vs []shape.Violation, sev shape.Severity) {
	for _, v := range vs {
		if v.Severity == sev {
			o.Report(base+v.Path, "%s", v)
		}
	}
}

// request returns the metaModel definition of the request a response
// answers, or nil when the version does not define it.
func request(o *engine.Observation) *metamodel.Request {
	reqs := validator(o.Session).Model().Requests
	for i := range reqs {
		if reqs[i].Method == o.Method {
			return &reqs[i]
		}
	}
	return nil
}
