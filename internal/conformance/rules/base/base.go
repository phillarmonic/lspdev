// Package base holds the base protocol rules: the JSON-RPC envelope,
// framing, request and response pairing, error codes, $/ requests, and
// cancellation. They apply to both LSP versions and to messages from
// either side.
package base

import "github.com/phillarmonic/lspdev/internal/conformance/engine"

var both = []string{"3.17", "3.18"}

// reqs names the same requirement in every version.
func reqs(id string) []string {
	return []string{"3.17/" + id, "3.18/" + id}
}

func init() {
	for _, f := range []engine.Factory{
		func() engine.Rule { return jsonrpcVersion{} },
		func() engine.Rule { return framing{} },
		func() engine.Rule { return everyRequestAnswered{} },
		func() engine.Rule { return answersOpenRequest{} },
		func() engine.Rule { return resultOrError{} },
		func() engine.Rule { return reservedErrorCodes{} },
		func() engine.Rule { return dollarRequests{} },
		func() engine.Rule { return requestCancelledOnlyWhenCancelled{} },
		func() engine.Rule { return cancelledStillAnswered{} },
	} {
		engine.Default.Register(f)
	}
}
