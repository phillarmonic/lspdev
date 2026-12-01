---
description: "Reference for lspdevtest, the public Go package that runs lspdev scenario suites and conformance checks from go test: Run, Check, targets, and options."
---

# lspdevtest Go API

`lspdevtest` is the only public Go package in lspdev. Everything else
lives under `internal/`. It runs [scenario suites](scenario-format.md)
and the [check](cli/check.md) probe battery from `go test`, and reports
every case as a subtest.

```go
import "github.com/phillarmonic/lspdev/lspdevtest"
```

[Testing from go test](../guides/go-testing.md) walks through a first
test.

## Functions

### Run

```go
func Run(t *testing.T, pattern string, opts ...Option) *Result
```

Runs the suites that `pattern` names. The pattern is a
`filepath.Glob` pattern, a directory, or a file. Directories are searched
for the `.yaml`, `.yml`, and `.json` suites directly in them, as `lspdev test` does. Every
case in every client profile and LSP version becomes a subtest named
`suite/case/client@spec`:

```text
--- FAIL: TestServer/hover/hover_shows_the_definition/vscode@3.17
    run.go:58:   FAIL  hover shows the definition [vscode@3.17] 18ms
                step 1 (hover)
                  text: an object has no text: expected a hover, signature help, MarkupContent, or string
                conformance error LSP-SHAPE-004 textDocument/hover: /contents missing-property: required property "contents" is missing
                  https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#metaModel
```

A failed or errored case fails its subtest with the same text
`lspdev test` prints: the failed assertions, their diffs, and the
conformance rules the server broke, with the spec section each one
cites. A skipped case skips its subtest. A suite that does not load
fails the test at once.

The cases run first, and the subtests report them afterwards, so
`go test -run` with a subtest name still runs every case in the
matched suites.

### Check

```go
func Check(t *testing.T, opts ...Option) *CheckResult
```

Runs `lspdev check` against the server. It opens the files in the
workspace, `testdata` by default, probes every feature the server
advertises, and judges each message against the conformance rules. Each
client profile and LSP version is a subtest. Every violation at or above
`WithFailOn` fails it, named by rule ID, with its spec citation. Check
needs a target option.

## Results

Run and Check return what happened, for tests that need more than pass
or fail:

```go
type Result struct {
	Cases   []Case
	Passed  int
	Failed  int // failed or errored
	Skipped int
}

type Case struct {
	Suite, Name, Client, Spec string
	Status string // passed, failed, error, or skipped
	Reason string
}

type CheckResult struct {
	Violations []Violation
}

type Violation struct {
	Rule, Severity, Message, Method string
	Citation                        string
	Client, Spec                    string
}
```

`CheckResult.Violations` holds every violation, including those below
`WithFailOn`.

## Targets

Without a target option, each suite runs against the `target` it names.
Check always needs one.

| Option | Server |
| --- | --- |
| `Command(argv ...string)` | A child process speaking LSP on stdin and stdout |
| `InProcess(serve func(io.Reader, io.Writer) error)` | The test's own process. `serve` gets the stream the client writes to and the stream it reads from, once per session, and serves until the reader ends |
| `TCP(addr string)` | A server already listening at `host:port` |

`InProcess` runs a server that takes its streams as arguments, such as
`NewServer(stdin, stdout)`, without building a binary. It talks over an
in-memory pipe, so the session and every message through it are the same
as over stdio, and the results match. lspdev's own tests check this
against its lab server.

## Options

| Option | Effect |
| --- | --- |
| `WithSpec(versions ...string)` | Run as these LSP versions, `3.17`, `3.18`, or `all`, replacing each suite's `spec` |
| `WithClientProfile(profiles ...string)` | Run as these [client profiles](../guides/client-profiles.md), or `all`, replacing each suite's `client_profiles` |
| `WithSettings(v any)` | Answer `workspace/configuration` with `v` as JSON. A suite's own `settings` win. Needs a target option |
| `WithUpdateGoldens(update bool)` | Rewrite golden files that are missing or differ instead of failing |
| `WithWorkspace(dir string)` | The directory Check opens. Default `testdata` |
| `WithFailOn(severity string)` | The lowest severity that fails Check: `error` (default), `warning`, or `info` |

## Golden files

Without `WithUpdateGoldens`, Run honours a `-update` flag that your test
package defines:

```go
var update = flag.Bool("update", false, "rewrite golden files")
```

```bash
go test ./... -run TestServer -update
```

## Stability

The exported API is locked by a test that compares it with
`lspdevtest/testdata/api.txt`. A change to the API changes that file in
the same commit, so it shows up in review.
