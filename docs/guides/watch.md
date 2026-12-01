---
description: "Rebuild a language server on every save, keep the last good binary, and see which scenario cases or conformance rules a change broke or fixed."
---

# Watch and rebuild a language server

While you work on a server, the question after every save is the same:
did that break anything? `lspdev watch` answers it without leaving the
editor. It rebuilds on every change, reruns your suites or a check
against the new build, and prints only what moved.

## Start watching

Point it at the sources, the build, and the suites:

```bash
lspdev watch --watch ./cmd --watch ./internal \
  --build 'go build -o {out} ./cmd/my-server' --artifact bin/my-server \
  suites/ -- bin/my-server --stdio
```

It builds once at the start and runs the suites, so you begin with a
baseline:

```text
[10:41:02] build ok, promoted bin/my-server (1.204s)
[10:41:03] suites 13 passed, 1 failed
           failing:
             hover: shows docs [vscode@3.17] failed
```

From then on, each line is about what you just did. A change that fixes
one case and breaks another says so:

```text
[10:43:11] change: internal/hover.go
[10:43:12] build ok, promoted bin/my-server (1.190s)
[10:43:13] suites 13 passed, 1 failed
           newly failing:
             hover: shows type [vscode@3.17] failed
           fixed:
             hover: shows docs [vscode@3.17] passed
```

The totals are the same, so only the case list tells you that something
moved.

## Broken builds are safe

Half the saves in a session do not compile. lspdev builds to a staging
file, `{out}`, and promotes it over `--artifact` only when the build
succeeds. A failed build prints the end of its log and the results of
the last good build, and leaves the binary alone:

```text
[10:41:21] build failed (nonzero, exit 1) in 412ms; bin/my-server is still build 1
           internal/hover.go:31:2: undefined: kind
[10:41:21] last results, build 1 at 10:41:03: suites 14 passed
```

So an editor or a second terminal that also runs `bin/my-server` keeps
working while you fix the error.

```mermaid
sequenceDiagram
  participant You
  participant Watch as lspdev watch
  participant Build as go build
  participant Server as bin/my-server
  You->>Watch: save
  Watch->>Build: build into bin/my-server.next
  alt build fails
    Build-->>Watch: exit 1 and log
    Watch-->>You: log and last results
  else build succeeds
    Build-->>Watch: exit 0
    Watch->>Server: rename .next over the artifact
    Watch->>Server: run suites and check
    Watch-->>You: what changed
  end
```

## Check instead of suites

Without suites, a [check](check.md) still catches protocol mistakes as
you go. Give it a workspace of example files:

```bash
lspdev watch --check ./examples --build 'go build -o {out} ./cmd/my-server' \
  --artifact bin/my-server -- bin/my-server --stdio
```

```text
[10:50:02] check 0 errors, 1 warning (was check 0 errors, 0 warnings)
```

Name suites as well to run both.

## Interpreted servers

A server that needs no build, such as one run with `go run`, `node`, or
`python`, can leave out `--build`. Every change then just reruns:

```bash
lspdev watch --watch ./server suites/ -- node ./server/main.js --stdio
```

## Choosing what triggers a build

By default every file under `--watch` counts, apart from version control
directories, build output, dependencies, and editor swap files.
`--include` narrows it:

```bash
lspdev watch --include '**/*.go' --include go.mod ...
```

Several saves in quick succession, as a formatter or a refactoring
makes, build once: lspdev waits for `--debounce` (200ms) of quiet first.
Saves during a build start one more build when it finishes, never two at
once.

## Stopping

Press Ctrl-C. lspdev stops a build in progress along with every process
it started, stops the server a suite is talking to, and exits 0.

## Next

- [`lspdev watch`](../reference/cli/watch.md) lists every flag.
- [Testing a server](testing.md) covers writing the suites watch reruns.
