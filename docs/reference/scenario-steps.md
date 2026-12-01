---
description: "Every step a scenario can run, from opening a document to hover, completion, navigation, rename, formatting, code actions, and commands, with one example each."
---

# Scenario steps

A step is one thing the editor does: open a file, type, ask for a hover,
pick a quick fix. Each step in a [suite](scenario-format.md) names
exactly one operation, and lspdev turns it into the LSP messages the
metaModel defines for that method. Captures, [assertions](assertions.md),
and `expect_error` then look at the answer.

```yaml
steps:
  - hover: {doc: main.lab, at: x_use}
    assert:
      - text: {contains: "let x = 1"}
```

## What every feature step shares

**Positions.** Wherever a step takes `at` or `range`, it accepts any of
the three [position forms](../guides/positions.md): a marker name, an explicit
`{line, character}`, or a text anchor `{find, occurrence, offset}`.
lspdev counts columns in the position encoding the server negotiated, so
the same suite works for a UTF-8 and a UTF-16 server.

**Opening.** A step about a document opens it first, if no earlier step
in the case did, with the text on disk and its markers stripped.

**Capabilities.** Before it sends anything, a step checks that the
server offers the method, either in its `initialize` capabilities or by
a registration since. When it does not, the step fails without
contacting the server, and says which capability is missing:

```text
FAIL  signature help [vscode@3.17] 4ms
      step 1 (signature_help): the server does not advertise textDocument/signatureHelp: capabilities.signatureHelpProvider is not set, and no registration added it
```

A missing capability fails the case like an assertion would (exit class
30), and the steps after it in the case do not run.

**Progress tokens.** Requests whose params take a `workDoneToken` carry
one, so a server that reports progress can. Requests whose partial
results are lists, such as `references` or `document_symbol`, also carry
a `partialResultToken`. lspdev collects the partial results as they
arrive and joins them with the final answer, in order, so an assertion
sees one complete list however the server chose to stream it. The
metaModel decides which methods take which token.

**Results.** The step's result is the response's `result`, as the
server sent it. Paths in assertions and captures start from there.

```mermaid
flowchart LR
  step["step"] --> cap{"server offers<br/>the method?"}
  cap -->|no| fail["step fails:<br/>capability error"]
  cap -->|yes| open["open the document<br/>if needed"]
  open --> send["send with positions<br/>and progress tokens"]
  send --> join["join partial results"]
  join --> check["captures, assertions,<br/>expect_error"]
```

## Documents

These steps change what the server sees. They are covered in the
[testing guide](../guides/testing.md#edit-then-check-again).

| Step | Sends | Fields |
| --- | --- | --- |
| `open` | `textDocument/didOpen` | `doc`, `language_id` |
| `change` | `textDocument/didChange` | `doc`, then `text` for the whole document or `edits` of `{range, text}` |
| `save` | `textDocument/didSave` | `doc` |
| `close` | `textDocument/didClose` | `doc` |
| `diagnostics` | waits for `publishDiagnostics`, or pulls | `doc`, `mode` (`push` or `pull`), `settle` |

```yaml
- change:
    doc: main.lab
    edits:
      - {range: undef, text: x}
- diagnostics: {doc: main.lab, mode: pull}
  assert:
    - diagnostics: {exact: true}
```

## Hover and help

### hover

`textDocument/hover` at a position.

```yaml
- hover: {doc: main.lab, at: x_use}
  assert:
    - text: {contains: "let x = 1"}
    - range: x_use
```

### signature_help

`textDocument/signatureHelp`, invoked by hand, as when the user asks for
help.

```yaml
- signature_help: {doc: main.go, at: {find: "(", offset: 1}}
  assert:
    - equals: 0
      path: $.activeParameter
```

### completion

`textDocument/completion`. With `trigger_character`, the request says
the user typed that character; without it, that they asked. With
`resolve: true`, every item goes through `completionItem/resolve` and is
replaced by the answer, so assertions see each item as the editor shows
it once the user lands on it.

```yaml
- completion: {doc: main.lab, at: end, resolve: true}
  assert:
    - labels:
        include: [let, x]
        kinds: {let: keyword, x: variable}
    - contains: {label: x, detail: "let x = 1"}
      path: $.items
```

`resolve` needs `completionProvider.resolveProvider`.

## Navigation

All of these take `doc` and `at`, and answer locations. The
[`locations` assertion](assertions.md) compares them by document and
range.

| Step | Sends |
| --- | --- |
| `definition` | `textDocument/definition` |
| `declaration` | `textDocument/declaration` |
| `type_definition` | `textDocument/typeDefinition` |
| `implementation` | `textDocument/implementation` |
| `references` | `textDocument/references` |
| `document_highlight` | `textDocument/documentHighlight` |

```yaml
- definition: {doc: main.lab, at: x_use}
  assert:
    - locations: [{doc: main.lab, range: x_def}]
```

`references` includes the declaration unless `include_declaration` is
`false`:

```yaml
- references: {doc: main.lab, at: x_use, include_declaration: false}
  assert:
    - count: 2
```

## Symbols and structure

### document_symbol

`textDocument/documentSymbol` for a document.

```yaml
- document_symbol: {doc: main.lab}
  assert:
    - symbols:
        - {name: x, kind: variable}
        - {name: y, kind: variable}
```

### workspace_symbol

`workspace/symbol` with a query. It names no document.

```yaml
- workspace_symbol: {query: Handler}
  assert:
    - labels: {include: [NewHandler]}
```

### folding_range

`textDocument/foldingRange` for a document.

```yaml
- folding_range: {doc: main.lab}
  assert:
    - equals: [{startLine: 0, endLine: 1}]
```

### semantic_tokens

`textDocument/semanticTokens/full`. The result keeps the server's
encoding, five integers per token, so a golden file is usually the right
assertion:

```yaml
- semantic_tokens: {doc: main.lab}
  assert:
    - golden: golden/main.tokens.json
```

### inlay_hint

`textDocument/inlayHint` over `range`, or the whole document when it has
none.

```yaml
- inlay_hint: {doc: main.go, range: body}
  assert:
    - contains: {label: ": int"}
```

### document_link and code_lens

`textDocument/documentLink` and `textDocument/codeLens` for a document.

```yaml
- code_lens: {doc: main_test.go}
  assert:
    - contains: {command: {title: "run test"}}
```

## Edits

These steps return edits and change nothing. The result is the
`WorkspaceEdit` or `TextEdit` list the server answered.

### prepare_rename and rename

`textDocument/prepareRename` at a position, and `textDocument/rename`
with `new_name`. With `apply: true`, the rename's edit is applied to the
workspace, files no step opened included, and an
[`after`](assertions.md#after) assertion can compare every file.

```yaml
- prepare_rename: {doc: main.lab, at: x}
  assert:
    - range: x_name
- rename: {doc: main.lab, at: x, new_name: count}
  assert:
    - golden: golden/rename-x.json
```

A name the server refuses is an error, which `expect_error` checks:

```yaml
- rename: {doc: main.lab, at: x, new_name: "1x"}
  expect_error: {message: "not a valid lab identifier"}
```

### formatting

`textDocument/formatting`, or `textDocument/rangeFormatting` when the
step has a `range`. `options` sets `tab_size` (default 4) and
`insert_spaces` (default true).

```yaml
- formatting: {doc: messy.lab, options: {tab_size: 2}}
  assert:
    - contains: {newText: "let a = 1"}
```

## Code actions and commands

### code_action

`textDocument/codeAction` over `range`. The request's context carries
the document's current diagnostics that touch the range, as an editor
sends them, and `only` when the step lists kinds.

```yaml
- code_action: {doc: main.lab, range: z, only: [quickfix]}
  assert:
    - labels: {include: ["Define z"]}
```

`select` picks one action: the first whose `title`, `kind`, `code`, and
`preferred` all match the fields given. A kind matches its sub-kinds, so
`quickfix` picks a `quickfix.import`, and `code` matches an action that
lists a diagnostic with that code. The step's result becomes that one
action, and a select that matches nothing fails the step with the
titles the server did offer. `resolve: true` then sends the action
through `codeAction/resolve`, which is how a lazy server fills in the
edit:

```yaml
- code_action:
    doc: main.lab
    range: z
    select: {kind: quickfix, preferred: true}
    resolve: true
  assert:
    - equals: "Define z"
      path: $.title
    - exists: true
      path: $.edit
```

`apply: true` does what an editor does when the user picks the action.
It resolves the action first when the action left its edit out and the
server resolves actions, applies the edit to the workspace, and runs the
action's command, whose `workspace/applyEdit` requests are applied as
they arrive. The server gets a `didChange` for every open document the
edit touched. An edit the workspace refuses fails the step, and when the
specification calls it the server's fault, overlapping edits or a stale
document version, the message names the conformance rule:

```text
step 1 (code_action): the server's edit breaks LSP-SEM-004, so it was not applied: ...
```

[Autofixes](../guides/autofixes.md) walks through `apply` with golden
after-files.

### execute_command

`workspace/executeCommand`. The command must be one the server lists in
`executeCommandProvider.commands`; any other fails the step and names
the ones it lists. `arguments` are sent as written, after `${...}`
expansion.

```yaml
- execute_command:
    command: lab.defineAll
    arguments: ["${root_uri}/main.lab"]
```

A command that edits through `workspace/applyEdit` gets the edit applied
to the open documents, and lspdev sends the server a `didChange` for
each, so a later `diagnostics` step sees the result.

## Interface

### snapshot

Records the server's capabilities and the registrations it has made so
far, in the [snapshot format](snapshot-format.md) `lspdev snapshot`
writes. It takes no fields and sends nothing. It does not wait for the
server to settle, so put it after a step that gives the server time to
register late capabilities. A golden assertion locks the result:

```yaml
- snapshot: {}
  assert:
    - golden: golden/interface.json
```

[Snapshots and diffs](../guides/snapshots-and-diffs.md) covers the
command-line form.

## Any other message

`request` and `notify` send a method with the params you write. They
skip the capability check and open nothing, so a raw request about a
document needs an `open` before it.

```yaml
- open: {doc: main.lab}
- request:
    method: textDocument/hover
    params:
      textDocument: {uri: "${root_uri}/main.lab"}
      position: {line: 1, character: 8}
- notify:
    method: workspace/didChangeConfiguration
    params: {settings: {lab: {strict: true}}}
```
