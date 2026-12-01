---
description: "Run lspdev scenario suites and conformance checks from go test with the lspdevtest package, against a binary or a Go language server running in process."
---

# Test a language server from go test

If your server is written in Go, its tests already run with `go test`.
The `lspdevtest` package puts lspdev there too: the same
[scenario suites](testing.md) and [check](check.md) as the command line,
with each case reported as a subtest. You don't need a separate CI step
or a binary on the `PATH`.

```bash
go get github.com/phillarmonic/lspdev
```

## Run your suites

Keep the suites next to the package, in `testdata`, and run them in one
test:

```go title="server_test.go"
package server_test

import (
	"io"
	"testing"

	"github.com/phillarmonic/lspdev/lspdevtest"
	"example.com/mylang/server"
)

func TestScenarios(t *testing.T) {
	lspdevtest.Run(t, "testdata/suites",
		lspdevtest.InProcess(func(r io.Reader, w io.Writer) error {
			return server.New(r, w).Serve()
		}),
	)
}
```

`InProcess` runs the server inside the test binary, over an in-memory
pipe. Each case gets a fresh server, so cases cannot leak state into
each other. A race in the server shows up under `go test -race`, and a
debugger stops at your breakpoints.

```text
=== RUN   TestScenarios/hover/shows_the_type/vscode@3.17
=== RUN   TestScenarios/hover/shows_the_type/neovim@3.17
--- FAIL: TestScenarios/hover/shows_the_type/neovim@3.17
        FAIL  shows the type [neovim@3.17] 4ms
              step 1 (hover)
                text: "x: string" does not contain "x: int"
```

Subtests are named `suite/case/client@spec`, and a failure prints what
`lspdev test` would print, including the conformance rule and the spec
section when the server broke one.

```mermaid
flowchart LR
  test["go test"] --> run["lspdevtest.Run"]
  run --> suites["load the suites"]
  suites --> cases["each case in each<br/>client and LSP version"]
  cases --> pipe["fresh server<br/>in process"]
  pipe --> sub["one subtest per case:<br/>pass, fail, or skip"]
```

## A binary or a running server

`Command` starts a binary instead, as `lspdev test -- argv` would:

```go
lspdevtest.Run(t, "testdata/suites/*.yaml", lspdevtest.Command("../bin/my-server", "--stdio"))
```

`TCP("localhost:7000")` connects to a server someone else started. With
no target option, each suite uses the `target` it names.

## Choose the matrix

A suite lists the client profiles and LSP versions it runs as. The
options replace those lists for the whole run:

```go
lspdevtest.Run(t, "testdata/suites",
	lspdevtest.InProcess(serve),
	lspdevtest.WithClientProfile("vscode", "neovim", "minimal"),
	lspdevtest.WithSpec("3.17", "3.18"),
)
```

## Check with no suites

`Check` needs only a few example files. It opens them, probes every
feature the server advertises, and fails on any conformance violation:

```go
func TestConformance(t *testing.T) {
	lspdevtest.Check(t,
		lspdevtest.InProcess(serve),
		lspdevtest.WithWorkspace("testdata/examples"),
		lspdevtest.WithSpec("all"),
	)
}
```

Each client profile and LSP version is a subtest. Each violation is an
error naming the rule, the method, and the spec section. To fail on
warnings too, add `lspdevtest.WithFailOn("warning")`.

## Golden files

Suites that compare with golden files rewrite them when you ask. Define
an `-update` flag in the test package, and Run follows it:

```go
var update = flag.Bool("update", false, "rewrite golden files")
```

```bash
go test ./server -run TestScenarios -update
git diff server/testdata
```

`lspdevtest.WithUpdateGoldens(true)` does the same without a flag.

## Use the results

`Run` and `Check` return what happened, for assertions the suites cannot
make, such as a floor on how many cases ran:

```go
res := lspdevtest.Run(t, "testdata/suites", lspdevtest.InProcess(serve))
if res.Passed < 50 {
	t.Errorf("only %d cases passed", res.Passed)
}
```

## Next

- [lspdevtest reference](../reference/lspdevtest.md) lists every function
  and option.
- [Scenario format](../reference/scenario-format.md) explains the suites.
