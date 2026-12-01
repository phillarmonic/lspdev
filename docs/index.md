---
description: "lspdev tests a language server against the LSP 3.17 and 3.18 specifications, with spec-cited conformance checks and declarative hover, diagnostics, and autofix scenarios."
---

# lspdev: test a language server against the LSP specification

For language server authors who only find protocol bugs when an editor
misbehaves, lspdev is a command-line conformance and test harness for the
Language Server Protocol. It drives your server through the whole lifecycle
over stdio or TCP and checks every message against the official LSP 3.17 or
3.18 metaModel.

Unlike editor smoke tests or a hand-rolled JSON-RPC client, every violation
lspdev reports names the spec section it breaks and a severity taken from the
spec's own MUST, SHOULD, and MAY wording.

```bash
go install github.com/phillarmonic/lspdev/cmd/lspdev@latest
lspdev check --workspace . -- gopls serve
```

## What a finding looks like

```text
error   LSP-SEM-004 #138 server textDocument/codeAction .../main.lab /result/0/edit/changes/.../1: edit 1 (0:2-0:5) overlaps edit 0 (0:0-0:3)
  https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#textEditArray
37 rules, LSP 3.17: 3 errors, 0 warnings, 0 info
```

The frame number, the side that sent it, the method, and a JSON pointer locate
the problem; the link is the sentence of the spec it breaks. The run exits 20,
so CI fails without parsing anything.

## What it checks

- **The lifecycle**: initialize, initialized, shutdown, exit, cancellation,
  and progress, in the order the spec requires.
- **Message shapes**: every request, response, and notification against the
  metaModel for the negotiated version.
- **Features you lock in tests**: hover, completion, definition, references,
  rename, symbols, formatting, diagnostics, and code actions.
- **Autofixes**: lspdev applies a server's WorkspaceEdit in memory and
  compares the files to golden copies, and flags overlapping edits and stale
  document versions.

```mermaid
flowchart LR
  A[lspdev] -->|stdio or TCP| S[Language server]
  S -->|responses and notifications| A
  A --> M[metaModel 3.17 / 3.18]
  A --> R[Report with spec citations]
  R --> E[Exit class for CI]
```

## In numbers

| Measure | Value |
| --- | --- |
| Conformance rules | 37, each with a spec citation |
| Requirements catalogued | 227 for 3.17, 259 for 3.18 |
| Client profiles | 7: `minimal`, `maximal`, `vscode`, `neovim`, `zed`, `lsp4ij`, `helix` |
| Lab server faults | 49, one named fault per behaviour under test |
| gopls v0.24.0, reference workspace | 231 requests, 0 violations, about 3 seconds |

[Spec coverage](reference/spec-coverage.md) says exactly which requirements
are tied to a rule today and which are not.

## In CI and in an agent loop

Every command ends in one [exit class](reference/cli/index.md#exit-classes):
20 for a protocol or conformance error, 30 for a failed assertion, 40 for an
interface change, 50 for a blown budget. `--format json` writes one deterministic
envelope per command, and `check --format sarif` writes a code-scanning log that
carries each rule's spec citation. Go servers can run the same checks from `go
test` through [`lspdevtest`](reference/lspdevtest.md), and coding agents get the
contract as an installable [skill](guides/ai-agents.md).

## Start here

- [Check your first language server](tutorials/first-check.md): five minutes
  from install to a failing, spec-cited report.
- [Check LSP conformance with zero authoring](guides/check.md)
- [Write declarative language server tests](guides/testing.md)
- [How lspdev compares](compare.md) with pytest-lsp, editor testing, and a
  hand-rolled client
- [FAQ](faq.md) and [compatibility](reference/compatibility.md)
- [CLI reference](reference/cli/index.md): commands and exit classes

lspdev is a sibling of [mcpdev](https://github.com/phillarmonic/mcpdev), which
does the same job for Model Context Protocol servers. The two share their
output conventions and exit classes.
