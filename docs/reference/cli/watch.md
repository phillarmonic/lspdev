---
description: "Rebuild a language server when its sources change, promote only builds that succeed, and rerun scenario suites or check against every good build."
---

# lspdev watch

```text
lspdev watch [flags] [SUITE...] -- server argv...
```

`watch` watches the server's sources. On every change it rebuilds the
server, promotes the build only when it succeeds, and reruns the suites
you name, `lspdev check`, or both, against the new binary. It prints
what changed since the last good run. It keeps going until you press
Ctrl-C.

```bash
lspdev watch --watch ./cmd --watch ./internal \
  --build 'go build -o {out} ./cmd/my-server' --artifact bin/my-server \
  suites/ -- bin/my-server --stdio

lspdev watch --check ./examples -- go run ./cmd/my-server --stdio
```

```text
[10:41:02] build ok, promoted bin/my-server (1.204s)
[10:41:03] suites 14 passed
[10:41:20] change: internal/hover.go
[10:41:21] build failed (nonzero, exit 1) in 412ms; bin/my-server is still build 1
           internal/hover.go:31:2: undefined: kind
[10:41:21] last results, build 1 at 10:41:03: suites 14 passed
[10:41:35] change: internal/hover.go
[10:41:36] build ok, promoted bin/my-server (1.188s)
[10:41:37] suites 13 passed, 1 failed (was suites 14 passed)
           newly failing:
             hover: shows the type [vscode@3.17] failed
```

Progress goes to stderr, one line per event, so it reads well in a
terminal and in a log.

## Builds and the last good binary

`--build` is the command that builds the server. lspdev splits it on
spaces and runs it without a shell, so quotes and pipes do not work. Put
anything more involved in a script. With `--artifact`, the command must
write the binary to `{out}`, which lspdev replaces with the artifact's
path plus `.next`. When the build succeeds, the new file is renamed over
the artifact. When it fails, the half-written file is removed and the
artifact is not touched. The server command after `--` runs the
artifact, so a broken build never replaces a working server.

```mermaid
flowchart LR
  change["file change"] --> debounce["wait for --debounce<br/>of quiet"]
  debounce --> build["run --build<br/>into {out}"]
  build -->|fails| keep["keep the artifact,<br/>print the log and<br/>the last results"]
  build -->|succeeds| promote["rename {out}<br/>over --artifact"]
  promote --> run["rerun suites<br/>and check"]
  run --> delta["print what changed"]
```

Without `--build`, every change just reruns, which suits a server started
with `go run` or an interpreter. Without `--artifact`, the build runs as
written and nothing is promoted.

Changes that arrive while a build or run is in progress are kept, and
start one more cycle when it ends. The artifact and its `.next` file
never start a build themselves.

## Stopping

Ctrl-C stops the build in progress and every process it started, stops
the server a suite or check is talking to, and exits 0. Builds run in a
process group of their own, so a compiler the build tool started dies
with it.

## Flags

`--build COMMAND`
:   The build command. `{out}` in it is where the binary goes.

`--artifact PATH`
:   The binary the server command runs. A build replaces it only when it
    succeeds. Needs `{out}` in `--build`.

`--build-timeout DURATION`
:   Stop a build that runs longer. Default `5m`.

`--check DIR`
:   Run [`lspdev check`](check.md) on this workspace after every good
    build.

`--watch DIR`
:   A directory to watch, with its subdirectories. Repeatable. Default
    the current directory.

`--include GLOB`
:   Only changes to matching paths start a build. Repeatable. `**/*.go`
    matches Go files at any depth.

`--exclude GLOB`
:   Ignore matching paths. Repeatable. Giving any replaces the defaults,
    which skip `.git`, `bin`, `dist`, `vendor`, `node_modules`, editor
    directories, and test binaries. Editor swap and backup files are
    always ignored.

`--debounce DURATION`
:   Wait this long after the last change before building, so one save
    of many files builds once. Default `200ms`.

`--spec`, `--client`
:   The LSP versions and client profiles to run suites and check as.
    Repeatable.

`--profile`, `--tcp`, `--config`, `--root`, `--settings`
:   Choose and reach the server as every server command does.

`--timeout DURATION`
:   Bound each run of the suites and of check. Default `30m`.

Suites are named like [`lspdev test`](test.md) takes them: files or
directories.

## Exit classes

| Code | When |
| --- | --- |
| 0 | Stopped with Ctrl-C or SIGTERM |
| 2 | Bad flags, nothing to run, or a directory that cannot be watched |

Failing builds, suites, and checks do not end watch: they are what it
reports.
