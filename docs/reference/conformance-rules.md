---
description: "Every conformance rule lspdev enforces, with its spec section, requirement ID, and severity."
---

# Conformance rules

A conformance rule checks one thing the LSP specification requires of a
server. lspdev watches every message of a session in both directions, and
each rule reports a violation when a message breaks its requirement.

`lspdev rules` prints the current list for a version:

```bash
lspdev rules                 # rules that run against LSP 3.17
lspdev rules --spec 3.18
lspdev rules --spec all
```

## What a rule declares

Every rule carries the same metadata, and the [`rules`](cli/rules.md)
command prints all of it:

| Field | Example | Meaning |
| --- | --- | --- |
| ID | `LSP-LIFE-001` | Stable and prefixed by family. IDs are never reused |
| Severity | `error` | Follows the cited wording |
| Versions | `3.17 3.18` | The LSP versions the rule runs against |
| Section | `shutdown` | The anchor of the spec section, which the citation links to |
| Requirements | `3.17/shutdown/SHOULD-002` | Sentences from the [requirement catalog](spec-coverage.md), one per version that has them |

Severity comes from the RFC 2119 keyword in the cited sentence:

| Keyword | Severity | Fails the run |
| --- | --- | --- |
| MUST, MUST NOT | `error` | Yes, exit class 20 |
| SHOULD, SHOULD NOT | `warning` | No |
| MAY, informational text | `info` | No |

3.17 and 3.18 are treated as separate specifications. A rule declared only
for 3.18 never runs in a 3.17 session, even if the message it looks for
shows up.

## What a violation records

```text
warning LSP-LIFE-003 #14 server textDocument/hover: textDocument/hover arrived after shutdown but did not fail with InvalidRequest (-32600)
  https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#shutdown
```

| Field | Meaning |
| --- | --- |
| `seq` | The message's position on the connection, counting from 1 in the order lspdev saw frames. `0` means the violation is about the session as a whole, such as a request that was never answered |
| `from` | `client` or `server`, the side that sent the message |
| `method` | The message's method. For a response, it is the method of the request it answers |
| `path` | A JSON pointer into the message, such as `/result/capabilities/hoverProvider` |
| `uri` | The document the violation is about, when there is one |
| `citation` | The spec section, for the version the session ran |
| `requirements` | The requirement IDs for that version |

## Output formats

The same report renders three ways. Text is the human default. JSON puts
the report under `result`:

```json
{"spec":"3.17","rules":["LSP-LIFE-003"],"violations":[{"rule":"LSP-LIFE-003","title":"...","severity":"warning","message":"...","spec":"3.17","section":"shutdown","citation":"https://...#shutdown","method":"textDocument/hover","requirements":["3.17/shutdown/SHOULD-002"],"seq":14,"from":"server"}],"counts":{"error":0,"warning":1,"info":0},"suppressed":0}
```

SARIF 2.1.0 is for code scanning tools such as GitHub's. Each rule becomes
a `reportingDescriptor` whose `helpUri` is the citation. Each violation
becomes a `result` with `level` `error`, `warning`, or `note`. A violation
about a document gets a location pointing at its URI, and `seq`, `from`,
`method`, and `path` go in the result's `properties`.

## Allow-lists and suppression

Some violations are known and accepted for now. An allow-list names rule
IDs whose violations are counted as `suppressed` rather than reported. A
suppression silences one rule, or every rule with `*`, for the documents
whose URI matches a glob such as `file:///work/generated/*`. The commands
that judge a session, starting with `check`, take both as flags or
configuration when they land.

An allow-listed ID that names no rule is a usage error (exit 2), so a typo
or a retired rule is not silently ignored. Suppressed violations never
affect the exit class.

## Exit classes

| Code | When |
| --- | --- |
| 0 | No error-level violations. Warnings and info are reported but do not fail |
| 20 | At least one error-level violation |
| 70 | A rule crashed. That is a bug in lspdev, and the report names the rule |

## Rules

Every rule below runs against both 3.17 and 3.18, and each one has a fault
in the [lab server](../contributing/lab-server.md) that breaks it and
nothing else. The tables are generated from the rule registry by
`internal/conformance/docgen`, and a test fails when they drift. After
adding or changing a rule, run
`go test ./internal/conformance/docgen -update`. A rule with no requirement ID enforces a sentence the
catalog does not extract, such as a definition or a table; its section is
still the citation.

### Base protocol

These rules judge messages from either side, so a client that misbehaves
toward a server is caught the same way.

<!-- rules:BASE -->
| ID | Severity | Rule | Section | Versions | Requirements |
| --- | --- | --- | --- | --- | --- |
| `LSP-BASE-001` | error | Every message carries "jsonrpc": "2.0" | `abstractMessage` | 3.17, 3.18 |  |
| `LSP-BASE-002` | error | Frames follow the base protocol header rules | `headerPart` | 3.17, 3.18 |  |
| `LSP-BASE-003` | error | Every request gets a response | `requestMessage` | 3.17, 3.18 | `requestMessage/MUST-001` |
| `LSP-BASE-004` | error | Every response answers exactly one open request | `requestMessage` | 3.17, 3.18 |  |
| `LSP-BASE-005` | error | A response carries a result or an error, never both | `responseMessage` | 3.17, 3.18 | `responseMessage/MUST-001`, `responseMessage/MUST_NOT-001` |
| `LSP-BASE-006` | warning | Error codes in the reserved ranges are defined codes | `responseMessage` | 3.17, 3.18 |  |
| `LSP-BASE-007` | error | Unknown $/ requests fail with MethodNotFound | `dollarRequests` | 3.17, 3.18 | `dollarRequests/MUST-001` |
| `LSP-BASE-008` | warning | RequestCancelled answers only cancelled requests | `cancelRequest` | 3.17, 3.18 |  |
| `LSP-BASE-009` | error | A cancelled request still gets a response | `requestMessage` | 3.17, 3.18 | `requestMessage/MUST-001` |
<!-- /rules -->

A few of them need a word on how they decide:

- `LSP-BASE-002` reports every header problem the frame reader recorded,
  such as a line ending in a bare `\n` or bytes before `Content-Length`,
  once per frame. The legacy `utf8` charset name is accepted, because the
  specification still allows it.
- `LSP-BASE-003` and `LSP-BASE-009` run when the session ends. They look
  at the requests still waiting and split them by whether the sender sent
  `$/cancelRequest`. A cancelled request still owes a response, usually
  RequestCancelled (-32800), so the two failures get different messages.
- `LSP-BASE-004` catches a second response to the same request and a
  response to an id nobody sent. A response with a null id is allowed only
  as a parse error or invalid-request error, for a message the receiver
  could not read.
- `LSP-BASE-006` looks at the JSON-RPC range (-32768 to -32000) and the
  LSP range (-32899 to -32800). A code there must be one the metaModel for
  the session's version defines. Codes outside both ranges belong to the
  server.
- `LSP-BASE-007` judges only lspdev's own `$/` requests, because lspdev
  implements none, so the server's answer must be MethodNotFound.

```mermaid
sequenceDiagram
    participant C as lspdev
    participant S as server
    C->>S: request id 7
    C->>S: $/cancelRequest id 7
    alt answered
        S-->>C: response id 7 (result, or RequestCancelled)
    else never answered
        Note over C,S: session ends with 7 still waiting
        Note over C: LSP-BASE-009
    end
```

### Lifecycle

<!-- rules:LIFE -->
| ID | Severity | Rule | Section | Versions | Requirements |
| --- | --- | --- | --- | --- | --- |
| `LSP-LIFE-001` | warning | Requests before initialize fail with ServerNotInitialized | `initialize` | 3.17, 3.18 | `initialize/SHOULD-002` |
| `LSP-LIFE-002` | error | The server sends nothing but logs and messages before answering initialize | `initialize` | 3.17, 3.18 |  |
| `LSP-LIFE-003` | warning | Requests after shutdown fail with InvalidRequest | `shutdown` | 3.17, 3.18 | `shutdown/SHOULD-002` |
| `LSP-LIFE-004` | warning | The exit code says whether shutdown came first | `exit` | 3.17, 3.18 | `exit/SHOULD-001` |
<!-- /rules -->

`LSP-LIFE-002` allows `window/showMessage`, `window/logMessage`,
`telemetry/event`, `window/showMessageRequest`, and `$/progress` while
initialize is pending. Anything else, such as diagnostics, breaks it.

`LSP-LIFE-004` needs the server's exit code, so it judges only a session
where lspdev launched the server and saw it exit after an `exit`
notification. The expected code is 0 after shutdown and 1 without it.

```mermaid
stateDiagram-v2
    [*] --> start
    start --> initializing: initialize
    initializing --> initialized: initialize result
    initialized --> shutdown: shutdown
    shutdown --> exited: exit, code 0
    initialized --> exited: exit, code 1
    start: start (requests fail -32002, LSP-LIFE-001)
    initializing: initializing (only logs and messages, LSP-LIFE-002)
    shutdown: shutdown (requests fail -32600, LSP-LIFE-003)
    exited: exited (LSP-LIFE-004)
```

### Message shape

Every message, in both directions, is checked against the metaModel of
the session's version: the method must exist, travel the right way, and
carry params, results, and error data of the declared types. The checks
come from the [shape validator](shape-validation.md),
so a path in a violation is a JSON pointer into the whole message, such as
`/result/contents` or `/params/textDocument/uri`.

<!-- rules:SHAPE -->
| ID | Severity | Rule | Section | Versions | Requirements |
| --- | --- | --- | --- | --- | --- |
| `LSP-SHAPE-001` | info | Methods are defined by the specification | `metaModel` | 3.17, 3.18 |  |
| `LSP-SHAPE-002` | error | Each side sends only the methods meant for its direction | `messageDocumentation` | 3.17, 3.18 |  |
| `LSP-SHAPE-003` | error | Params match the metaModel | `metaModel` | 3.17, 3.18 |  |
| `LSP-SHAPE-004` | error | Results match the metaModel | `metaModel` | 3.17, 3.18 |  |
| `LSP-SHAPE-005` | error | Error data matches the metaModel | `responseError` | 3.17, 3.18 |  |
| `LSP-SHAPE-006` | info | Messages carry only the members the metaModel declares | `metaModel` | 3.17, 3.18 |  |
<!-- /rules -->

Each shape problem is its own violation, and the message names what went
wrong at that path:

```text
error   LSP-SHAPE-004 #9 server textDocument/hover /result/contents: /contents no-matching-variant: ...
  https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#metaModel
```

How the family decides:

- A method the version does not define is only `info` under
  `LSP-SHAPE-001`, because servers and clients may add their own. Its
  params are not checked, since there is no type to check them against.
  Unknown `$/` methods are left to `LSP-BASE-007`.
- `LSP-SHAPE-002` uses the metaModel's `messageDirection`. A server that
  sends `textDocument/didSave` breaks it; methods marked `both`, such as
  `$/progress`, never do.
- A missing required member, a wrong type, a value outside an integer
  range, an unknown enum value in a closed enumeration, or a `null` the
  type does not allow is an error under `LSP-SHAPE-003` or `004`.
- `LSP-SHAPE-004` judges only successful responses. A response with both
  a result and an error is `LSP-BASE-005`'s business.
- `LSP-SHAPE-005` runs only for the requests that declare an error data
  type, such as `textDocument/diagnostic` with
  `DiagnosticServerCancellationData`.
- A member the metaModel does not declare is `info` under
  `LSP-SHAPE-006`. In strict mode the engine reports it as an error under
  `LSP-SHAPE-003` or `004` instead, and `006` stays quiet.

### Capability consistency

A server's initialize result is a set of promises, and the client's
capabilities are a set of limits. These rules hold the server to both for
the rest of the session.

<!-- rules:CAP -->
| ID | Severity | Rule | Section | Versions | Requirements |
| --- | --- | --- | --- | --- | --- |
| `LSP-CAP-001` | error | Advertised methods do not fail with MethodNotFound | `capabilities` | 3.17, 3.18 |  |
| `LSP-CAP-002` | warning | Server requests use only client features the client offered | `initialize` | 3.17, 3.18 | `initialize/SHOULD-006` |
| `LSP-CAP-003` | warning | Dynamic registration only where the client allows it | `initialize` | 3.17, 3.18 | `initialize/SHOULD-006` |
| `LSP-CAP-004` | warning | Snippets only for clients with snippetSupport | `initialize` | 3.17, 3.18 | `initialize/SHOULD-006` |
| `LSP-CAP-005` | warning | Markdown hover only for clients that accept Markdown | `initialize` | 3.17, 3.18 | `initialize/SHOULD-006` |
| `LSP-CAP-006` | error | The position encoding is one the client offered | `serverCapabilities` | 3.17, 3.18 |  |
| `LSP-CAP-007` | error | Semantic tokens stay inside the advertised legend | `textDocument_semanticTokens` | 3.17, 3.18 | `textDocument_semanticTokens/MUST-003` |
| `LSP-CAP-008` | warning | Code action commands are listed in executeCommandProvider | `textDocument_codeAction` | 3.17, 3.18 | `textDocument_codeAction/SHOULD-001` |
<!-- /rules -->

The client-side rules all rest on one sentence of the initialize section:
a missing client capability means the client lacks it. So a client that
sends `{}` as its capabilities has said no to snippets, Markdown hover,
progress, configuration requests, and every dynamic registration.

Which capability gates which method comes from the metaModel. The 3.18
metaModel records a `serverCapability` and a `clientCapability` for each
method, and lspdev uses that table for 3.17 sessions too, since no 3.17
method changed its gate in 3.18. For example, `completionItem/resolve` is
gated by `completionProvider.resolveProvider`, so `LSP-CAP-001` also
catches a server that advertises resolve support and then refuses it.

- `LSP-CAP-002` covers server requests such as
  `window/workDoneProgress/create`, `workspace/configuration`,
  `workspace/applyEdit`, and the `refresh` requests.
  `window/showMessageRequest` is exempt, because its client capability
  only describes extras.
- `LSP-CAP-003` looks at each registration in `client/registerCapability`
  and wants `dynamicRegistration` set on the client capability of the
  registered method, such as
  `workspace.didChangeWatchedFiles.dynamicRegistration`.
- `LSP-CAP-004` checks `insertTextFormat` on completion items, on the
  list's `itemDefaults`, and on resolved items.
- `LSP-CAP-006` accepts only `utf-16` when the client offered no
  encodings.
- `LSP-CAP-007` checks the token type index and the modifier bits of every
  token in `semanticTokens/full` and `range` results against the legend in
  `semanticTokensProvider`.

Because these rules depend on what the client offered, the same server can
pass with one [client profile](../guides/client-profiles.md) and fail with
another. A server that always returns snippets is fine for the `maximal`
profile and breaks `LSP-CAP-004` under `minimal`.

### Semantic invariants

A result can fit its type and still be wrong about the document it
describes. These rules judge results against the client's view of each
open document: the text and version lspdev built from `didOpen`,
`didChange`, and `didClose`, with positions counted in the negotiated
encoding.

<!-- rules:SEM -->
| ID | Severity | Rule | Section | Versions | Requirements |
| --- | --- | --- | --- | --- | --- |
| `LSP-SEM-001` | error | Ranges address the document they name | `position` | 3.17, 3.18 |  |
| `LSP-SEM-002` | info | No diagnostics for a document the client just closed | `textDocument_publishDiagnostics` | 3.17, 3.18 |  |
| `LSP-SEM-003` | error | Diagnostics name a document version the client sent | `textDocument_publishDiagnostics` | 3.17, 3.18 |  |
| `LSP-SEM-004` | error | Text edits in one array never overlap | `textEditArray` | 3.17, 3.18 | `textEditArray/MUST-001` |
| `LSP-SEM-005` | error | Versioned edits name the document's current version | `textDocumentEdit` | 3.17, 3.18 |  |
| `LSP-SEM-006` | error | Completion edits are on one line and contain the request position | `textDocument_completion` | 3.17, 3.18 | `textDocument_completion/MUST-001`, `textDocument_completion/MUST-002` |
| `LSP-SEM-007` | error | A symbol's selectionRange lies inside its range | `textDocument_documentSymbol` | 3.17, 3.18 | `textDocument_documentSymbol/MUST-001` |
| `LSP-SEM-008` | info | A hover range contains the hovered position | `textDocument_hover` | 3.17, 3.18 |  |
| `LSP-SEM-009` | error | Semantic token data is well formed | `textDocument_semanticTokens` | 3.17, 3.18 |  |
| `LSP-SEM-010` | error | Folding ranges stay inside the document | `textDocument_foldingRange` | 3.17, 3.18 | `textDocument_foldingRange/MUST-001`, `textDocument_foldingRange/MUST-002` |
<!-- /rules -->

`LSP-SEM-001`, `004`, and `005` look at every range, edit array, and
versioned edit anywhere in a server message: results, the params of
`publishDiagnostics`, and the edit in `workspace/applyEdit`. Each range is
judged against the document it belongs to. That is the request's document
by default, or the one a `uri`, `targetUri`, `textDocument.uri`, or
`changes` key names. Ranges in documents the client has not opened are
skipped, because lspdev has no text to judge them by.

```mermaid
flowchart LR
    m[server message] --> w[walk every member]
    w --> r{a Range?}
    r -- yes --> u{document open?}
    u -- yes --> t[resolve start and end in the negotiated encoding]
    t --> v[LSP-SEM-001 on a bad line, a split code point, or an inverted range]
    w --> e{a TextEdit array?}
    e -- yes --> a[apply with the workspace edit rules]
    a --> o[LSP-SEM-004 on overlap]
```

A few decisions worth knowing:

- A character past the end of its line is not a violation. The
  specification says it defaults back to the line length. A line past the
  end of the document, or a character that splits a code point, such as
  the middle of a UTF-16 surrogate pair, is a violation.
- A range only has to fit one of the document's recent texts: the
  current one or any of the 16 before it, including the text of an
  earlier open that was since closed. A server answers about the text it
  had, and the client may have edited, or closed and reopened, the
  document before the answer arrives. `lspdev fuzz` found that race.
- Overlap uses the same check the workspace uses when it applies edits,
  so several inserts at one position stay legal and keep their order.
- `LSP-SEM-002` ignores diagnostics for files the client never opened,
  because servers may report on the whole project. It also ignores
  diagnostics tagged with a version the document had while it was open:
  those can cross the `didClose` on the wire.
- `LSP-SEM-005` skips edits with a `null` version, which apply to any
  version.
- `LSP-SEM-005` also accepts any version the document has had since the
  request was sent, since the client may have edited it while the
  server answered. For `workspace/applyEdit`, which the server sends on
  its own, any of the document's 16 most recent versions is accepted.
- `LSP-SEM-006` checks `textEdit` ranges, both ranges of an
  `InsertReplaceEdit`, and the list's `itemDefaults.editRange`.
- `LSP-SEM-009` checks that the data holds whole five-integer tokens on
  lines the document has. Legend indexes are `LSP-CAP-007`'s job.

The engine judges a result against the document as it is when the result
arrives, and keeps the document's 16 most recent texts and versions so
that `LSP-SEM-001`, `LSP-SEM-005`, `LSP-SEM-009`, and `LSP-SEM-010` can
tell an answer about text the client has since changed from a wrong one. Other rules still judge
against the current text, so a client that edits a document while a
request about it is in flight can see them do so.

