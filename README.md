# LSPDev: test a language server against the LSP specification

For language server authors who only find protocol bugs when an editor
misbehaves, lspdev is the conformance and test harness that drives your server
over stdio or TCP and checks every message against the official LSP 3.17 or
3.18 metaModel. Unlike editor smoke tests or a hand-rolled JSON-RPC client,
every violation it reports names the spec section it breaks.

Documentation: [phillarmonic.github.io/lspdev](https://phillarmonic.github.io/lspdev/)

## See it fail

Point `lspdev check` at a server and a few source files. You write no tests:
the server's advertised capabilities decide what gets probed. Here it catches
a quick fix whose two edits overlap, which an editor would refuse to apply:

```console
$ ./bin/lspdev check --workspace testdata/check/lab -- ./bin/lablsp --fault semantic.overlapping-quickfix
Checked lablsp 0.1.0 as vscode, LSP 3.17, utf-16: 2 files, 63 requests
  exercised  hoverProvider        textDocument/hover        10
  exercised  codeActionProvider   textDocument/codeAction   3
  ...
error   LSP-SEM-004 #138 server textDocument/codeAction .../main.lab /result/0/edit/changes/.../1: edit 1 (0:2-0:5) overlaps edit 0 (0:0-0:3)
  https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#textEditArray
37 rules, LSP 3.17: 3 errors, 0 warnings, 0 info
lspdev: 3 conformance violation(s) at error or above
$ echo $?
20
```

The same fix is offered in both workspace files, so one fault produces three
violations across two rules. The lab server ships in this repository with 49
named faults, one per rule it breaks, so you can reproduce this transcript from a checkout. The [first check tutorial](https://phillarmonic.github.io/lspdev/tutorials/first-check/) walks through it.

## Install

lspdev is one binary for Linux, macOS, and Windows. It needs Go 1.27
to build.

```bash
go install github.com/phillarmonic/lspdev/cmd/lspdev@latest
lspdev version
```

From a checkout, `xdrun install` does the same. Other options are on the
[installation page](https://phillarmonic.github.io/lspdev/reference/installation/).

## What the numbers are

- **37 conformance rules**, each citing its spec section, with severity taken
  from the spec's own MUST, SHOULD, and MAY wording. `lspdev rules` lists them.
- **227 and 259 requirements** catalogued from the 3.17 and 3.18
  specifications, with coverage tracked against a committed baseline that can
  only go up. `lspdev coverage --summary` prints it.
- **231 requests in about 3 seconds** against gopls v0.24.0 on the reference
  workspace in `testdata/dogfood/reference/go`, with zero violations.

## What it does

| Command                                                 | What you get                                                                                                                                                    |
| ------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `check`                                                 | Zero-authoring conformance probe battery, as text, JSON, or SARIF                                                                                               |
| `test`                                                  | Declarative YAML scenarios for hover, completion, navigation, diagnostics, rename, and code actions, across client profiles and LSP versions, with JUnit output |
| `snapshot`, `diff`                                      | Lock the interface a server advertises and fail when a change alters it                                                                                         |
| `proxy`, `record`, `replay`                             | Sit between a real editor and your server, record the session, turn it into a suite, or replay it against a new build                                           |
| `fuzz`                                                  | Seeded random sessions of edits and storms, shrunk to a reproducer suite                                                                                        |
| `bench`                                                 | Startup, first diagnostics, per-method percentiles, and peak memory against budgets and a baseline                                                              |
| `watch`                                                 | Rebuild on save, keep the last good binary, rerun suites or check                                                                                               |
| `inspect`, `request`, `hover`, `diagnostics`, `actions` | One-shot probes for when you are debugging by hand                                                                                                              |

Go servers can run the same suites and checks from `go test` through the
[`lspdevtest`](https://phillarmonic.github.io/lspdev/reference/lspdevtest/) package, in process or against a
binary.

```mermaid
flowchart LR
  A[lspdev] -->|stdio or TCP| S[Your language server]
  S -->|responses and notifications| A
  A --> M[metaModel 3.17 / 3.18]
  A --> R[Report with spec citations]
  R --> E[Exit class for CI]
```

## How it compares

|                                               | lspdev                        | pytest-lsp                    | Editor smoke testing | Hand-rolled JSON-RPC client |
| --------------------------------------------- | ----------------------------- | ----------------------------- | -------------------- | --------------------------- |
| Checks every frame against the metaModel      | Yes                           | Partly, through typed parsing | No                   | Only what you write         |
| Cites the spec section for each violation     | Yes                           | No                            | No                   | No                          |
| Finds bugs with no tests written              | Yes, `check`                  | No                            | Partly, by hand      | No                          |
| Plays several editors' client capabilities    | Yes, seven built-in profiles  | Yes, for some editors         | One editor at a time | You configure them          |
| Tests written in a general-purpose language   | Go only, through `lspdevtest` | Yes, Python and pytest        | No                   | Yes                         |
| Shows how the result renders in a real editor | No                            | No                            | Yes                  | No                          |

The [comparison page](https://phillarmonic.github.io/lspdev/compare/) covers each alternative and when to
pick it instead.

## For CI and coding agents

Every command returns one exit class, so scripts branch on a number instead of
parsing text: 20 for a protocol or conformance error, 30 for a failed
assertion, 40 for an interface change, 50 for a blown budget, 60 for an
indeterminate result. `--format json` prints one deterministic envelope per
command. The conventions match [mcpdev](https://github.com/phillarmonic/mcpdev),
its sibling for Model Context Protocol servers. See
[GitHub Actions](https://phillarmonic.github.io/lspdev/guides/github-actions/) and
[AI agents](https://phillarmonic.github.io/lspdev/guides/ai-agents/).

## What it does not do

- It tests servers, not clients. There is no fake server for testing an
  editor extension.
- It speaks stdio and TCP. Named pipes and Node IPC are out of scope (for now).
- It does not check every requirement yet: 11 of 50 MUSTs and 5 of 162 SHOULDs
  in 3.17 are tied to a rule today. The shape rules validate every message
  against the metaModel on top of that. [Spec coverage](https://phillarmonic.github.io/lspdev/reference/spec-coverage/)
  lists exactly what is and is not checked.

More in the [FAQ](https://phillarmonic.github.io/lspdev/faq/).

## Documentation

| Topic                           | Page                                                                                     |
| ------------------------------- | ---------------------------------------------------------------------------------------- |
| Install and `version`           | [Installation](https://phillarmonic.github.io/lspdev/reference/installation/)            |
| Your first check                | [Tutorial](https://phillarmonic.github.io/lspdev/tutorials/first-check/)                 |
| Zero-authoring conformance      | [Check](https://phillarmonic.github.io/lspdev/guides/check/)                             |
| Scenario suites                 | [Declarative tests](https://phillarmonic.github.io/lspdev/guides/testing/)               |
| Autofixes and rename            | [Autofixes](https://phillarmonic.github.io/lspdev/guides/autofixes/)                     |
| Testing from Go                 | [`lspdevtest`](https://phillarmonic.github.io/lspdev/reference/lspdevtest/)              |
| Proxy, record, and replay       | [Recordings](https://phillarmonic.github.io/lspdev/guides/recordings/)                   |
| Interface snapshots             | [Snapshots and diffs](https://phillarmonic.github.io/lspdev/guides/snapshots-and-diffs/) |
| Performance budgets             | [Bench](https://phillarmonic.github.io/lspdev/guides/bench/)                             |
| Watch and rebuild               | [Watch](https://phillarmonic.github.io/lspdev/guides/watch/)                             |
| Commands, output, exit classes  | [CLI reference](https://phillarmonic.github.io/lspdev/reference/cli/)                    |
| Every rule                      | [Conformance rules](https://phillarmonic.github.io/lspdev/reference/conformance-rules/)  |
| Versions, transports, platforms | [Compatibility](https://phillarmonic.github.io/lspdev/reference/compatibility/)          |
| GitHub Actions                  | [GitHub Actions](https://phillarmonic.github.io/lspdev/guides/github-actions/)           |
| AI agents and the skill         | [AI agents](https://phillarmonic.github.io/lspdev/guides/ai-agents/)                     |
| When something goes wrong       | [Troubleshooting](https://phillarmonic.github.io/lspdev/guides/troubleshooting/)         |

## Development

Automation runs on [drun](https://github.com/phillarmonic/drun):

```bash
xdrun --list
xdrun ci
```

`xdrun ci` is the required gate: vet, lint, tests, spec coverage baseline,
build, security, and a strict documentation build. Changes are recorded in
[CHANGELOG.md](CHANGELOG.md), and [Contributing](https://phillarmonic.github.io/lspdev/contributing/)
covers the architecture and how to add a rule.

## License

MIT. See [LICENSE](LICENSE).
