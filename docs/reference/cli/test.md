---
description: "Run declarative scenario suites against a language server, across a client profile and LSP version matrix, with conformance observing, and report as text, JSON, or JUnit."
---

# lspdev test

```text
lspdev test [flags] SUITE... [-- server argv...]
```

`test` runs [scenario suites](../scenario-format.md). Each case starts a
fresh server session on a fresh copy of the suite's workspace, runs its
steps in order, checks the [assertions](../assertions.md), and shuts the
server down. The [conformance rules](../conformance-rules.md) observe
every message the whole time.

```bash
lspdev test suites/hover.yaml
lspdev test suites/                       # every .yaml, .yml, and .json in it
lspdev test --client all --spec all suites/ -- ./bin/my-server --stdio
lspdev test --format junit suites/ > junit.xml
```

```text
lab sync (suites/lab-sync.yaml)
  PASS  diagnostics follow the text [vscode@3.17] 61ms
  FAIL  raw requests and captures [vscode@3.17] 9ms
        step 2 (request): 1 assertion(s) failed
          text: the text does not contain "let x = 2"
            ```lab
            let x = 1
            ```
  SKIP  a skipped case [vscode@3.17]: the server has no inlay hints yet

3 cases: 1 passed, 1 failed, 1 skipped
```

## How a run goes

lspdev loads every suite before it starts anything. A suite with a
problem stops the run with class 2, listing every problem, and no server
starts. A file in a directory that holds a server snapshot rather than a
suite is skipped, so a baseline can live beside the suites; naming that
file as an argument says what it is.

```mermaid
flowchart TD
  load["load and check every suite"] -->|a problem| usage["exit 2"]
  load --> cell["for each client profile × LSP version"]
  cell --> kase["for each case"]
  kase --> ws["copy the workspace to a temporary directory,<br/>markers stripped"]
  ws --> init["start the server: initialize, initialized"]
  init --> steps["run each step: send, capture, assert"]
  steps --> down["shutdown, exit, record the exit code"]
  down --> verdict["conformance verdict for the case"]
  verdict --> kase
```

The cells run one after another, and so do the cases. A case's
workspace is removed when the case ends.

A step that fails an assertion does not stop its case: the next step
runs, so one run shows every broken assertion. Three things do stop a
case, because the steps after them would only repeat the failure:

- the server answers with a JSON-RPC error the step did not expect with
  `expect_error`,
- a capture finds nothing at its path,
- the session itself breaks, such as a server that exits.

## Pass, fail, error, skip

| Status | When |
| --- | --- |
| `passed` | Every assertion passed and no conformance violation reached `fail_on` |
| `failed` | An assertion failed, a step got an error it did not expect, or a violation reached `fail_on` |
| `error` | The case could not finish: the server did not start, closed the connection, or the case ran out of time |
| `skipped` | The case sets `skip` |

A conformance violation fails the case even when every assertion
passed. The report names the rule and the spec section it cites:

```text
  FAIL  save and close [vscode@3.17] 182ms
        conformance error LSP-SEM-001 textDocument/publishDiagnostics: range 7:0-7:1 does not address file:///tmp/lspdev-case-326768505/clean.lab at version 1: start line-out-of-range
          https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#position
```

## The server

Each suite names its own server in `target`. The command line can
replace it for every suite, which is how a CI job tests a freshly built
binary:

```bash
lspdev test suites/ -- ./bin/my-server --stdio
lspdev test --profile staging suites/
lspdev test --tcp 127.0.0.1:9257 suites/
```

A suite's own `command` runs with the suite's directory as its working
directory, unless it sets `cwd`, so a relative path in the argv is
relative to the suite.

## Output

Text is the default. A suite that ran more than one cell names the
matrix in its header line, after the suite's name and file: `5 cases × 4
cells`. Cases that errored the same way, such as every case of a suite
whose server never started, are printed once with a count.
JSON writes one envelope holding every suite, case, step, and assertion
result, on success and on failure alike:

```json
{"ok":false,"command":"test","error":"wrong hover [vscode@3.17]: step 2 (request): 1 assertion(s) failed","class":"assertion","exit_code":30,"result":{"suites":[...],"counts":{"passed":3,"failed":1,"errored":0,"skipped":0}}}
```

JUnit writes one `testsuite` per suite file and one `testcase` per case
and cell, named `case [profile@spec]`. A failed case carries a `failure`
whose `type` is `assertion` or `conformance`, an errored case an
`error`, and a skipped case `skipped`. `--junit FILE` writes the same
XML to a file next to whatever `--format` prints, so one run can feed a
terminal and a CI test report together.

Secret values never appear in any output: lspdev replaces them with
`[secret]`.

## Flags

`--client PROFILE`, `--spec VERSION`
:   Repeatable, and both take `all`. They replace the suites'
    `client_profiles` and `spec`.

`--run REGEXP`
:   Only run the cases whose name matches.

`--fail-on error|warning|info|never`
:   Replace every suite's `conformance.fail_on`.

`--update`
:   Write golden files that are missing or differ, and pass. Review the
    diff before you commit it.

`--case-timeout DURATION`
:   Bound each case whose suite sets no `defaults.timeout` and which sets
    no `timeout` of its own. Default `30s`.

`--timeout DURATION`
:   Bound the whole run. Default `30m`.

`--format text|json|junit`
:   The output. Default: the global `--format`.

`--junit FILE`
:   Also write a JUnit XML report to this file.

`--profile NAME`, `--tcp HOST:PORT`, `--config FILE`
:   Replace every suite's target with a [profile](../config.md) or a
    listening server. `--config` also says where a suite's own profile
    target is looked up.

## Exit classes

When cases fail in different ways, the worst class wins, in the order of
this table from 70 up.

| Code | When |
| --- | --- |
| 0 | Every case passed or was skipped |
| 2 | Bad flags, a suite that does not load, or a secret whose environment variable is empty |
| 70 | A rule crashed, which is a bug in lspdev |
| 10 | A server could not be started or reached |
| 30 | An assertion failed, or a step got an error it did not expect |
| 20 | A conformance violation reached `fail_on`, or the server broke the lifecycle |
| 60 | A case or the run ran out of time |
