package assert

import (
	"fmt"
	"strings"

	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// ExpectError checks a step's expect_error against the server's answer:
// got is its JSON-RPC error, or nil when it answered with a result.
func ExpectError(want *schema.ExpectError, got *jsonrpc.ResponseError) Result {
	r := Result{Matcher: "expect_error", Actual: got}
	switch {
	case got == nil:
		r.Message = "the server answered with a result, not an error"
	case want.Code != nil && int64(*want.Code) != got.Code:
		r.Message = fmt.Sprintf("expected error code %d, got %d: %s", *want.Code, got.Code, got.Message)
	case want.Message != "" && !strings.Contains(got.Message, want.Message):
		r.Message = fmt.Sprintf("the error message %q does not contain %q", got.Message, want.Message)
	default:
		r.Passed = true
	}
	return r
}
