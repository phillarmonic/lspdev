---
description: "Run the zero-authoring conformance check: open a workspace, probe every advertised capability, and report spec-cited violations as text, JSON, or SARIF."
---

# lspdev check

```text
lspdev check [flags] [-- server argv...]
```

`check` opens the files of a workspace on the server, sends every request
the server's capabilities advertise at sample positions, applies the code
actions it offers to a sandbox copy of the workspace, and runs the whole
lifecycle. The [conformance rules](../conformance-rules.md) judge every
frame in both directions. You write nothing: the server's own
capabilities decide what is probed.

```bash
lspdev check --workspace ./examples -- gopls serve
lspdev check --workspace testdata --include '*.lab' --client all --spec all -- ./bin/lablsp
lspdev check --format sarif -- my-server --stdio > lsp.sarif
```

```text
Checked lablsp 0.1.0 as vscode, LSP 3.17, utf-16: 2 files, 62 requests
  exercised  foldingRangeProvider                textDocument/foldingRange   2
  exercised  hoverProvider                       textDocument/hover          9
  exercised  codeActionProvider.resolveProvider  codeAction/resolve          2
  exercised  executeCommandProvider              workspace/executeCommand    1
  ...
  code actions: 1 applied in the sandbox, 0 refused
37 rules, LSP 3.17: 0 errors, 0 warnings, 0 info
```

## What it sends

```mermaid
flowchart TD
  init["initialize, initialized"] --> open["didOpen every workspace file"]
  open --> settle["wait up to 2s for diagnostics"]
  settle --> doc["per file: positional methods at each sample,<br/>then whole-document methods, code actions last"]
  doc --> follow["follow-ups from results:<br/>resolve, hierarchy calls, color presentation, token delta"]
  follow --> actions["apply code actions to a sandbox,<br/>run the commands they carry"]
  actions --> ws["workspace/symbol, workspace/diagnostic,<br/>an unknown $/ request"]
  ws --> sync["didChange, willSave, didSave, didClose"]
  sync --> down["shutdown, exit, record the exit code"]
```

Every request goes only where the server's capabilities advertise it.
The capability paths come from the metaModel, so a method `check` knows
how to build is never sent to a server that did not ask for it, and a
method newer than the chosen LSP version is never sent at all.

The sample positions in each file are, in order: every
[fixture marker](../../guides/positions.md) when the file has any (the
markers are stripped before the file is opened), a few identifier starts,
the start of the first and the middle line, and the end of the file.
Positions are counted in the negotiated encoding, so a file with
characters outside the Basic Multilingual Plane tests that the server
counts columns the same way.

Code actions are resolved when the server says it resolves them and the
action needs it. Each edit is then applied to a fresh copy of the open
files, as the client has them, with the same rules the workspace uses
when it applies an edit. Nothing reaches the disk or the server. An edit
that does not apply is listed as refused, with the reason. A command the
action carries is run with `workspace/executeCommand` when
`executeCommandProvider` lists it. Any `workspace/applyEdit` the server
sends back is applied to lspdev's copy and synced with `didChange`, as
an editor does.

!!! warning "Commands run on the real server"

    The server runs a command however it likes, and some servers write
    files. Pass `--no-commands` to skip `workspace/executeCommand` on a
    workspace you care about.

## The capability summary

Each cell lists every method the server advertises, with what `check`
did about it:

| Status | Meaning |
| --- | --- |
| `exercised` | Sent at least once. The count says how often, and how many were answered with an error |
| `not-reached` | `check` has a probe for it, but no result gave it anything to ask about, such as a `completionItem/resolve` when no completion had an item |
| `skipped` | `check` never sends it, for the reason given. File operations and workspace folder changes are skipped |

An answer with an error is not a violation by itself. The rules decide
what is wrong.

## Matrix runs

`--spec` and `--client` repeat, and both take `all`. Each pair is one
cell: a session of its own, judged by the rules of its own LSP version.

```bash
lspdev check --client vscode --client neovim --spec all -- my-server
```

The cells run one after another. A server that cannot be reached in one
cell stops the run with class 10, and everything checked so far is still
printed.

## Output

Text is the default. JSON writes one envelope with every cell's
capability summary, code actions, and full [report](../conformance-rules.md#what-a-violation-records),
on success and on failure alike:

```json
{"ok":false,"command":"check","error":"1 conformance violation(s) at error or above","class":"protocol","exit_code":20,"result":{"workspace":"...","cells":[...]}}
```

SARIF writes a SARIF 2.1.0 log with one run per cell. Each run's
properties carry its `clientProfile` and `spec`.

## Flags

`--workspace DIR`
:   The directory whose files are opened, which is also the workspace
    root the server is told about. Default `.`. Hidden directories,
    `node_modules`, `target`, and `__pycache__` are skipped, and so are
    binary files and files over 512 KiB. The `--root` server flag names
    the workspace too when `--workspace` is not given; giving both with
    different directories is a usage error, and the message names both
    paths. The same directory spelt two ways, such as a relative
    `--workspace` and the absolute root a profile resolves to, counts as
    one directory.

`--include GLOB`
:   Only open files whose name or slash path relative to the workspace
    matches. Repeatable.

`--max-files N`
:   Open at most this many files. Default 50. The summary says how many
    more matched.

`--identifiers N`
:   Identifiers to sample in each file. Default 3.

`--seed N`
:   Pick the sampled identifiers pseudo-randomly with this seed. The
    default, 0, spreads them evenly from the first to the last, and both
    give the same positions on every run.

`--request-timeout DURATION`
:   Bound each probe. Default `5s`. A request that runs out is cancelled
    with `$/cancelRequest` and counted as timed out, and the rules judge
    whether the server still answers it.

`--quiet DURATION`
:   How long diagnostics must stay unchanged after the files open.
    Default `250ms`.

`--no-commands`
:   Never send `workspace/executeCommand`.

`--strict`
:   Treat members the metaModel does not declare as errors.

`--allow RULE`
:   Count this rule's violations as suppressed. Repeatable.

`--fail-on error|warning|info`
:   The lowest severity that fails the check. Default `error`.

`--format text|json|sarif`
:   The output. Default: the global `--format`.

`--spec VERSION`, `--client PROFILE`
:   Repeatable. See [matrix runs](#matrix-runs). `--client-profile` is
    the same as `--client`.

`--timeout DURATION`
:   Bound the whole run. Default `2m`.

The other [server flags](index.md#server-flags) choose the server.

## Exit classes

| Code | When |
| --- | --- |
| 0 | No violation at or above `--fail-on` |
| 2 | Bad flags, or a workspace with no text files to open |
| 10 | The server could not be started or reached |
| 20 | A violation at or above `--fail-on`, or the server broke the lifecycle, such as exiting with a non-zero code after shutdown |
| 60 | `--timeout` ran out before every cell finished |
| 70 | A rule crashed, which is a bug in lspdev |

## Calibration

`internal/integration/reference_test.go` runs `check` against gopls and
typescript-language-server, on a clean workspace and on one with compiler
errors, unused imports, and unformatted code, so diagnostics, code actions,
formatting, and rename all return real edits. Any error-level violation
fails the test: on a mature server it is either a rule bug or a server
defect worth writing down. Run it with `xdrun integration`. The TypeScript
half needs `typescript-language-server` on `PATH` and `LSPDEV_TSSERVER`
naming a TypeScript 5 `tsserver.js`, because TypeScript 7 ships none.

The warnings the clean runs report are genuine. gopls returns Markdown
hovers to the `minimal` client profile, which never offered Markdown
(`LSP-CAP-005`), and asks for `workspace/applyEdit` from a client that does
not advertise it (`LSP-CAP-002`). typescript-language-server answers a hover
on `new` with the range of the class name after it (`LSP-SEM-008`, info).
