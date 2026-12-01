---
description: "How the conformance engine runs rules over a session, and how to add a rule with its citation, lab fault, and tests."
---

# Writing conformance rules

The engine in `internal/conformance/engine` judges a session. Rules live in
families under `internal/conformance/rules/<family>/`, and the engine knows
nothing about any particular rule.

## How a session is judged

```mermaid
flowchart LR
  conn[jsonrpc.Conn] -- "tap: every frame, both directions" --> eng[Engine.Observe]
  eng --> state[Session state]
  state --> obs[Observation]
  obs --> r1[rule A]
  obs --> r2[rule B]
  r1 -- Report --> v[(violations)]
  r2 -- Report --> v
  v --> sup{allow-list or suppression?}
  sup -- yes --> count[suppressed count]
  sup -- no --> rep[Report: text, JSON, SARIF]
```

`engine.New` makes a fresh instance of every rule that applies to the
session's LSP version, so a rule can keep state between messages. The
engine's `Tap` goes into `client.Config.Tap`, or any other `jsonrpc` tap.
Taps run on the connection's goroutines, so the engine serializes
observations, and a rule never has to lock anything.

Before rules see a frame, the engine updates the session state they share:

- the lifecycle `Phase`: start, initializing, initialized, shutdown,
  exited
- the negotiated position `Encoding`, UTF-16 until the initialize result
  says otherwise
- both raw capability objects
- the requests still waiting for a response
- every document the client has open, at its current version and content

For a response, the `Observation` carries the request it answers and that
request's method, so a rule about `textDocument/hover` results checks
`o.Method == "textDocument/hover"` whichever direction the request came
from.

`Engine.Report` runs any rule that also implements `Finisher` once, for
checks about the whole session, such as a request that never got a
response. A rule that panics does not take down the connection. The panic
becomes a rule error, and the run exits 70.

## Adding a rule

A rule is a type with `Meta` and `Check`:

```go
type noRequestsAfterShutdown struct{}

func (noRequestsAfterShutdown) Meta() engine.Meta {
	return engine.Meta{
		ID:       "LSP-LIFE-001",
		Title:    "No requests after shutdown",
		Severity: engine.SeverityError,
		Versions: []string{"3.17", "3.18"},
		Section:  "shutdown",
		Requirements: []string{
			"3.17/shutdown/MUST_NOT-001",
			"3.18/shutdown/MUST_NOT-001",
		},
	}
}

func (noRequestsAfterShutdown) Check(o *engine.Observation) {
	if o.From == engine.Server && o.Message != nil && o.Message.ID != nil &&
		o.Message.Method != "" && o.Session.Phase >= engine.PhaseShutdown {
		o.Report("/method", "the server sent %s after shutdown", o.Message.Method)
	}
}

func init() {
	engine.Default.Register(func() engine.Rule { return noRequestsAfterShutdown{} })
}
```

Then add the family's import to `internal/conformance/rules/all/all.go`.

Three things are checked for you:

- `Register` panics on an ID that is not `LSP-<FAMILY>-<NNN>`, a missing
  version or section, or a duplicate ID.
- `TestEveryRuleCitesTheSpecification` in `rules/all` runs
  `engine.Validate` on every registered rule. Every cited requirement
  must exist in the catalog, belong to a version the rule runs against,
  sit under the rule's section, and at least one must carry the rule's
  severity.
- A rule for a version it does not list never runs, so a 3.18-only check
  cannot fire on a 3.17 session.

Every rule also ships with:

1. A fault in `testdata/servers/lablsp/lab/faults_<family>.go` that makes the
   [lab server](lab-server.md) break exactly that rule.
2. A test that the well-behaved lab server gives no violation for it.
3. A test that the fault gives exactly the expected violation.

A rule is never merged on a reading of the spec alone.

`TestEveryRuleIsTestedAndCited` in `rules/all` enforces that list. It reads
the family test files and fails when a rule has no lab fault mapped to it in a
test, when a mapped fault is not one the lab server lists, when the family has
no `conftest.ExpectNone` test, when the section is not an anchor name, or when
a cited requirement is missing from `testdata/coverage/baseline.json`. A fault
counts as mapped when a table row names the rule ID and the fault together, or
when a test function names only that rule and its faults.

`TestEveryRuleSectionIsASpecAnchor` also checks every section against the
anchors in the upstream specification text. It needs a checkout of
`microsoft/language-server-protocol` and is skipped without one:

```sh
LSPDEV_SPEC_ROOT=~/repos/language-server-protocol \
  go test ./internal/conformance/rules/all/ -run SectionIsASpecAnchor
```
