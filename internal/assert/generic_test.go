package assert_test

import (
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/assert"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

const hover = `{"contents":{"kind":"markdown","value":"let x = 1"},"range":{"start":{"line":1,"character":9},"end":{"line":1,"character":10}},"n":null}`

func TestEquals(t *testing.T) {
	c := ctx(t, hover)
	expectPass(t, `{"equals":"let x = 1","path":"$.contents.value"}`, c)
	expectPass(t, `{"equals":null,"path":"$.n"}`, c)
	expectPass(t, `{"equals":{"contents":{"kind":"markdown","value":"let x = 1"},"n":null},"ignore":["$.range"]}`, c)
	r := expectFail(t, `{"equals":{"kind":"plaintext","value":"let x = 1"},"path":"$.contents"}`, c,
		"equals $.contents: values differ", "--- expected", "+++ actual", `-  "kind": "plaintext"`, `+  "kind": "markdown"`)
	if r.Expected == nil || r.Actual == nil {
		t.Error("a failure carries both values")
	}
	expectFail(t, `{"equals":1,"path":"$.missing"}`, c, "$.missing does not exist in the result")
}

func TestSubset(t *testing.T) {
	c := ctx(t, `[{"label":"x","kind":6},{"label":"y","kind":6,"detail":"int"}]`)
	expectPass(t, `{"subset":[{"label":"y","detail":"int"},{"label":"x"}]}`, c)
	expectFail(t, `{"subset":[{"label":"y","detail":"string"}]}`, c, `$: no element matches {"detail":"string","label":"y"}`, "--- expected")
	expectFail(t, `{"subset":{"label":"x"}}`, c, "$: expected an object, got [")
	expectFail(t, `{"subset":{"label":"x","sortText":"a"},"path":"$[0]"}`, c, "$.sortText is missing")
}

func TestContainsAndMatches(t *testing.T) {
	c := ctx(t, `{"items":[{"label":"x","kind":6}],"text":"hello world"}`)
	expectPass(t, `{"contains":"world","path":"$.text"}`, c)
	expectPass(t, `{"contains":{"label":"x"},"path":"$.items"}`, c)
	expectFail(t, `{"contains":{"label":"z"},"path":"$.items"}`, c, `{"label":"z"} is not in the value`, `"label": "x"`)
	expectFail(t, `{"contains":"x","path":"$.items[0].kind"}`, c, "the value is a number, not a string or an array")
	expectPass(t, `{"matches":"^hello \\w+$","path":"$.text"}`, c)
	expectFail(t, `{"matches":"^bye","path":"$.text"}`, c, `"hello world" does not match /^bye/`)
	expectFail(t, `{"matches":"x","path":"$.items"}`, c, "the value is an array, not a string")
}

func TestExistsAndCount(t *testing.T) {
	c := ctx(t, `{"items":[{"label":"x"},{"label":"y"}],"isIncomplete":false}`)
	expectPass(t, `{"exists":true,"path":"$.isIncomplete"}`, c)
	expectPass(t, `{"exists":false,"path":"$.missing"}`, c)
	expectFail(t, `{"exists":true,"path":"$.missing"}`, c, "$.missing does not exist")
	expectFail(t, `{"exists":false,"path":"$.items"}`, c, "$.items exists, and should not")
	expectPass(t, `{"count":2,"path":"$.items"}`, c)
	expectPass(t, `{"count":2,"path":"$.items[*].label"}`, c)
	expectPass(t, `{"count":0,"path":"$.items[*].detail"}`, c)
	expectFail(t, `{"count":3,"path":"$.items"}`, c, "count $.items: expected 3, got 2", `"label": "y"`)
	expectFail(t, `{"count":1,"path":"$.isIncomplete"}`, c, "the value is a boolean, which has no size")
}

func TestSchema(t *testing.T) {
	c := ctx(t, hover)
	expectPass(t, `{"schema":{"type":"object","required":["contents"]}}`, c)
	expectFail(t, `{"schema":{"type":"object","required":["documentation"]}}`, c, "the value does not match the inline schema", "documentation")
	expectFail(t, `{"schema":{"type":"string"},"path":"$.range"}`, c, "schema $.range: the value does not match")
	expectFail(t, `{"schema":"nope.json"}`, c, "read nope.json")
}

func TestRange(t *testing.T) {
	// The hover range is x_use's in UTF-8: the é before it is two bytes.
	c := ctx(t, `{"contents":"x","range":`+rangeJSON(t, "x_use")+`}`)
	expectPass(t, `{"range":"x_use"}`, c)
	expectPass(t, `{"range":{"find":"x +"}}`, ctx(t, `{"range":{"start":{"line":1,"character":11},"end":{"line":1,"character":14}}}`))
	expectFail(t, `{"range":"undef"}`, c, "range $.range: expected 1:15-1:16, got 1:11-1:11")
	expectFail(t, `{"range":"x_use","path":"$.contents"}`, c, `"x" is not a range`)
	expectFail(t, `{"range":"gone"}`, c, `no marker named "gone"`)
}

// A position marker compared as a range is a zero-width range, so a
// mismatch against a token span says which marker is the wrong kind.
func TestRangeOverAPositionMarkerSaysSo(t *testing.T) {
	c := ctx(t, `{"range": `+rangeJSON(t, "def")+`}`)
	expectFail(t, `{"range":"x_use"}`, c, `"x_use" is a position marker`, "the range is empty")
	// The same marker passes against the empty range it names.
	zero := ctx(t, `{"range": `+rangeJSON(t, "x_use")+`}`)
	expectPass(t, `{"range":"x_use"}`, zero)
}

func TestLatencyAndViolations(t *testing.T) {
	c := ctx(t, "")
	c.Duration = 120 * time.Millisecond
	expectPass(t, `{"latency":"200ms"}`, c)
	expectFail(t, `{"latency":"100ms"}`, c, "took 120ms, more than 100ms")
	expectPass(t, `{"no_violations":true}`, c)
	c.Violations = []engine.Violation{{Rule: "LSP-SEM-004", Severity: engine.SeverityError, Method: "textDocument/rename", Message: "edits overlap"}}
	expectFail(t, `{"no_violations":true}`, c, "1 conformance violation(s)", "error LSP-SEM-004 textDocument/rename: edits overlap")
}

func TestExpectError(t *testing.T) {
	code := -32601
	want := &schema.ExpectError{Code: &code, Message: "not found"}
	if r := assert.ExpectError(want, &jsonrpc.ResponseError{Code: -32601, Message: "method not found"}); !r.Passed {
		t.Error(r)
	}
	for got, msg := range map[*jsonrpc.ResponseError]string{
		nil: "answered with a result",
		{Code: -32602, Message: "method not found"}: "expected error code -32601, got -32602",
		{Code: -32601, Message: "nope"}:             `"nope" does not contain "not found"`,
	} {
		if r := assert.ExpectError(want, got); r.Passed || !contains(r.Message, msg) {
			t.Errorf("%v: %s", got, r)
		}
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
