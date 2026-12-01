---
description: "How the lspdev source tree is laid out, which packages depend on which, and the design rules that keep it modular."
---

# Architecture

lspdev keeps each concern in its own package under `internal/`. Only
`lspdevtest/` is public Go API. An arrow points from a package to one it uses.

## The path every server command takes

`cmd/lspdev` hands argv to `internal/cli`, which picks one command package
under `internal/app/`. That package opens a session, and the session owns the
client, the transport, and the child process.

```mermaid
flowchart TD
  cmd[cmd/lspdev] --> cli[internal/cli]
  cli --> app["internal/app/check, test, inspect,<br/>request, proxy, snapshot,<br/>diff, watch, rules"]
  app --> session[internal/app/session]
  session --> client[internal/client]
  session --> clientprofile[internal/clientprofile]
  session --> document[internal/document]
  client --> jsonrpc[internal/jsonrpc]
  client --> transport[internal/transport]
  client --> diagstore[internal/diagstore]
  transport --> process[internal/process]
  client --> protocol[internal/protocol<br/>lsp317 / lsp318]
  document --> protocol
```

## The two ways to judge a server

`check` plans probes from the advertised capabilities and applies code
actions to an in-memory workspace. `test` loads scenario suites and runs each
case in its own session. Both hand every frame to the same conformance engine.

```mermaid
flowchart LR
  check[app/check] --> probe[internal/probe]
  check --> workspace[internal/workspace]
  check --> engine[internal/conformance/engine]
  test[app/test] --> runner[internal/scenario/runner]
  runner --> schema[internal/scenario/schema]
  runner --> ops[internal/scenario/ops]
  runner --> assert[internal/assert]
  runner --> engine
  ops --> probe
  ops --> fixture[internal/fixture]
  engine --> rules["conformance/rules<br/>base, capability,<br/>lifecycle, semantic, shape"]
  rules --> shape[internal/shape]
  rules --> metamodel[internal/metamodel]
  shape --> metamodel
  metamodel --> data["metamodel/data<br/>3.17 and 3.18 metaModel.json"]
  engine --> spec[internal/spec]
  engine --> sarif[internal/render/sarif]
```

## Package responsibilities

| Package | Owns |
| --- | --- |
| `cmd/lspdev` | `main`: parse argv and exit with the class `internal/cli` returns. |
| `lspdevtest` | The public Go API: `Run`, `Check`, targets, and options for `go test`. |
| `internal/cli` | Argument parsing and command dispatch. Each command lives in `cmd_<name>.go` and registers itself, so adding one never edits a shared list. |
| `internal/app/session` | Opening and closing one session against a target: client profile, transport, process, and documents. The first and last step of every command that talks to a server. |
| `internal/app/check`, `test`, `inspect`, `request`, `proxy`, `snapshot`, `diff`, `watch`, `rules` | What each command does, apart from flags and output. |
| `internal/config` | Finding, parsing, and validating `lspdev.toml` profiles. |
| `internal/errclass` | The exit-class vocabulary. |
| `internal/jsonrpc` | The LSP base protocol: Content-Length framing and JSON-RPC 2.0 messages. |
| `internal/transport` | stdio, TCP, and listening connections. |
| `internal/process` | Starting, supervising, and stopping server processes. |
| `internal/client` | A typed LSP client over a transport: requests, notifications, cancellation, and the settle rules. |
| `internal/clientprofile` | The client capability profiles: minimal, maximal (generated from the metaModel), and captures of VS Code, Neovim, Zed, LSP4IJ, and Helix. |
| `internal/document` | The document model: line index, UTF-8/16/32 positions, markers, content changes, and TextEdit application. |
| `internal/diagstore` | Diagnostics per document from push or pull, and deciding when they have settled. |
| `internal/protocol` | The runtime the generated packages share: nullable values, or-type matchers, scalar types, and the method table. |
| `internal/protocol/lsp317`, `lsp318` | Message types and or-type matchers generated from the vendored metaModels, in `*_gen.go` files that are never edited by hand. |
| `internal/metamodel`, `metamodel/data` | Decoding the official `metaModel.json`, and the embedded 3.17 and 3.18 copies. |
| `internal/shape` | Checking raw JSON against a metaModel type and reporting every mismatch as a JSON-Pointer violation. |
| `internal/spec` | The catalogs of normative requirements extracted from the 3.17 and 3.18 specification text. |
| `internal/probe` | Planning what `check` sends: advertised methods, sample positions, and follow-up requests. |
| `internal/workspace` | An in-memory file set that applies WorkspaceEdits by the client's rules: document changes in order, version checks, create, rename, and delete. |
| `internal/fixture` | Marker-annotated documents turned into clean text plus named positions and ranges. |
| `internal/scenario/schema`, `runner`, `ops`, `suitefile` | Loading and validating suites, running each case per client and spec cell, turning steps into LSP requests, and writing generated suites in key order. |
| `internal/assert` | Matchers over a step's result: generic JSON, LSP-aware hovers, diagnostics, locations, completion items, symbols, and golden files. |
| `internal/golden`, `jsonpath`, `unidiff` | Golden-directory comparison, the small JSON path dialect, and unified diffs. |
| `internal/conformance/engine` | Running rules over a session's frames and building the report. Each family lives in `rules/<family>/`, and `rules/all` registers them. See [writing conformance rules](rules.md). |
| `internal/conformance/docgen` | Keeping the rule tables in `docs/reference/conformance-rules.md` in step with the registry. |
| `internal/coverage` | Joining the rules with the requirement catalog and reporting the coverage baseline. |
| `internal/trace`, `proxy`, `replay`, `record2scenario` | The JSONL recording format, the byte-for-byte pass-through, replay with fresh ids, and conversion into a scenario suite. |
| `internal/perf`, `procstats` | Startup, per-method latency, peak memory, and reading a process's memory. |
| `internal/fuzz`, `buildrun`, `watch` | Seeded random sessions, staging a build and promoting it only on success, and coalescing file changes into one rebuild. |
| `internal/snapshot`, `diff` | The deterministic interface file and the classification of each change to it. |
| `internal/render`, `render/sarif`, `render/junit` | Human and JSON output, SARIF 2.1.0, and JUnit XML. |
| `internal/release` | Checksummed archives for the six release targets. |
| `internal/version` | The build identity `lspdev version` prints. |
| `internal/testkit`, `integration` | Helpers for lspdev's own tests, and the opt-in runs against real servers. |

Generation commands live beside the code they feed: `internal/metamodel/gen`
and its `cmd/protogen`, `internal/spec/extract` and `cmd/reqgen`,
`internal/clientprofile/internal/genmaximal`, and
`internal/release/cmd/pack`. See [code generation](codegen.md).

## Design rules

- Message shapes come from the vendored metaModel, never from hand-written
  structs or a third-party LSP library.
- Every conformance rule cites the spec section it enforces and ships with a
  fault in the lab server plus a passing and a failing test.
- Positions are UTF-16 code units unless the negotiated encoding says
  otherwise, and every column goes through `internal/document`.
- In proxy mode nothing but LSP traffic is written to stdout.
- A file that starts mixing responsibilities gets split.
