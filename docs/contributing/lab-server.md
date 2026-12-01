---
description: "The lab language server lspdev tests itself against: the toy language, what it implements, and how named faults make it break one rule at a time."
---

# The lab language server

lspdev's own tests need a server whose behaviour is known exactly: one that
follows LSP 3.17 to the letter by default, and that can break one rule on
request. That server is `lablsp`, in `testdata/servers/lablsp`. It is a Go
program in the lspdev module that uses the same generated protocol types
and document model as lspdev itself. The server lives in package `lab`,
and `main.go` only serves it over stdio, so tests can also run it in
process through [`lspdevtest.InProcess`](../reference/lspdevtest.md).

## The lab language

Lab documents are a list of lines:

```text
let x = 1          # defines x
let y = x + z      # uses x, and z, which is never defined
y
```

- `let NAME = EXPR` defines `NAME`. `EXPR` can use other names.
- Any other line is an expression.
- `#` starts a comment that runs to the end of the line.

Identifiers are ASCII (`[A-Za-z_][A-Za-z0-9_]*`), and `let` is the only
keyword. Comments and expressions can hold any UTF-8, so a test document can
put `é` or `𝄞` in front of a name and check that every column is counted in
the negotiated position encoding. The language has one diagnostic: a name
used but never defined, reported as an error with code `undefined`.

## What it implements

| Area | Methods |
| --- | --- |
| Lifecycle | `initialize`, `initialized`, `shutdown`, `exit`, `$/setTrace` |
| Sync | `didOpen`, `didChange` (incremental), `didClose` |
| Navigation | `hover`, `definition`, `references`, `documentSymbol`, `rename` |
| Completion | `completion`, `completionItem/resolve` |
| Diagnostics | `publishDiagnostics` on every change, plus `textDocument/diagnostic` |
| Edits | `formatting`, `codeAction`, `codeAction/resolve`, `workspace/executeCommand`, which calls `workspace/applyEdit` |
| Tokens | `textDocument/semanticTokens/full` |
| Folding | `textDocument/foldingRange`, one range per run of two or more `let` lines |

It honours the client capabilities that change an answer:

- It negotiates the position encoding, taking the client's first offered
  `positionEncodings` entry, or UTF-16 when the client offers none.
- Hover is Markdown if the client lists it in `hover.contentFormat`, and
  plain text otherwise.
- Rename and quick fixes return versioned `documentChanges` when the client
  supports them, and a `changes` map when it doesn't.
- Quick-fix edits are left for `codeAction/resolve` when the client's
  `resolveSupport` lists `edit`.
- The "define all" source action is only offered when the client supports
  `workspace/applyEdit`.

Pull diagnostics carry a result id of the form `<uri>#<version>`. A pull
whose `previousResultId` names the current version gets an `unchanged`
report. `workspace/diagnostic` reports every open document, sorted by
URI. When the request carries a `partialResultToken`, it streams one
`$/progress` per document and returns an empty final result.

After `initialized`, it sends what a real server sends once the client
is ready, each only when the client advertised support:

- `client/registerCapability` for `workspace/didChangeWatchedFiles` with
  the glob `**/*.lab` and the id `lab-watch`, when
  `didChangeWatchedFiles.dynamicRegistration` is set.
- `workspace/configuration` for the section `lab`, when
  `workspace.configuration` is set.
- `window/workDoneProgress/create` for the token `lab/index`, then
  `$/progress` begin, report, and end, when `window.workDoneProgress` is
  set.

Before `initialize`, every request fails with `ServerNotInitialized`
(-32002). `shutdown` is answered only once every earlier request has its
response on the wire, so `exit` never cuts one off. Requests run
concurrently, so the server counts a request as open from the moment the
read loop sees it until its response frame is written. After `shutdown`,
every request fails with `InvalidRequest`.
`exit` ends the process with code 0 after `shutdown` and code 1 without it.

## Faults

A fault makes the server break exactly one rule. Turn faults on with
`--fault`, which you can repeat:

```bash
go run ./testdata/servers/lablsp --fault hover.byte-columns --fault lifecycle.exit-zero-without-shutdown
go run ./testdata/servers/lablsp --list-faults
```

An unknown name stops the server before it reads any input. It exits with
code 2 and lists the faults it does know.

| Fault | What it breaks |
| --- | --- |
| `base.wrong-jsonrpc-version` | Answers `documentSymbol` with `"jsonrpc": "1.0"` |
| `base.lf-headers` | Ends the header lines of the `documentSymbol` response with `\n` instead of `\r\n` |
| `base.no-response` | Never answers `documentSymbol` |
| `base.duplicate-response` | Answers `documentSymbol` twice |
| `base.result-and-error` | Answers `documentSymbol` with both a result and an error |
| `base.no-result-or-error` | Answers `documentSymbol` with neither a result nor an error |
| `base.reserved-error-code` | Fails `documentSymbol` with -32850, a reserved code the specification does not define |
| `base.spurious-request-cancelled` | Fails `documentSymbol` with RequestCancelled although it was never cancelled |
| `base.ignore-cancelled` | Never answers a `documentSymbol` request once the client cancels it |
| `base.answer-dollar-request` | Answers `$/` requests with null instead of MethodNotFound |
| `hover.byte-columns` | Reports the hover range in UTF-8 bytes whatever encoding was negotiated |
| `hover.missing-contents` | Answers hover with a range but without `contents` |
| `lifecycle.answer-before-initialize` | Answers requests that arrive before initialize |
| `lifecycle.notify-during-initialize` | Sends `publishDiagnostics` before it answers initialize |
| `lifecycle.answer-after-shutdown` | Answers requests that arrive after shutdown |
| `lifecycle.exit-zero-without-shutdown` | Exits with code 0 when no shutdown came first |
| `lifecycle.malformed-initialize-result` | Answers initialize with a string `capabilities` |
| `capability.hover-method-not-found` | Advertises `hoverProvider` but fails hover with MethodNotFound |
| `capability.unoffered-progress` | Sends `window/workDoneProgress/create` whatever the client offered |
| `capability.unoffered-registration` | Registers its file watcher dynamically whatever the client offered |
| `capability.snippet-without-support` | Answers completion with a snippet item whatever the client offered |
| `capability.markdown-hover` | Answers hover in Markdown for a plain-text client |
| `capability.unoffered-encoding` | Picks `utf-8` even when the client did not offer it |
| `capability.token-outside-legend` | Returns a semantic token whose type is past the end of the legend |
| `capability.unlisted-command` | Returns a code action command that `executeCommandProvider` does not list |
| `semantic.diagnostic-out-of-bounds` | Publishes an extra diagnostic on a line past the end of the document |
| `semantic.position-inside-surrogate` | Answers definition with a range that starts inside a surrogate pair |
| `semantic.diagnostics-after-close` | Publishes a diagnostic for a document right after it closes |
| `semantic.future-diagnostic-version` | Tags diagnostics with a version the client never sent |
| `semantic.overlapping-quickfix` | Returns a quick fix whose two edits overlap |
| `semantic.stale-edit-version` | Answers rename with a versioned edit for version 0 |
| `semantic.completion-edit-elsewhere` | Returns a completion edit range that misses the request position |
| `semantic.selection-outside-range` | Returns a symbol whose `selectionRange` is outside its `range` |
| `semantic.hover-range-elsewhere` | Returns a hover range that misses the hovered position |
| `semantic.token-data-truncated` | Returns semantic token data whose length is not a multiple of five |
| `semantic.folding-past-end` | Returns a folding range that ends past the last line |
| `shape.hover-contents-number` | Answers hover with `contents` set to `42` |
| `shape.hover-string-range` | Answers hover with a range written as a string |
| `shape.hover-extra-member` | Adds an undeclared member to the hover result |
| `shape.null-completion-resolve` | Answers `completionItem/resolve` with `null` |
| `shape.diagnostic-error-data` | Fails `textDocument/diagnostic` with error data whose `retriggerRequest` is a string |
| `shape.unknown-method` | Sends a `lab/indexed` notification after `initialized` |
| `shape.wrong-direction` | Sends `textDocument/didSave` after `initialized` |
| `shape.log-message-type` | Sends `window/logMessage` with `type` `"info"` after `initialized` |
| `stress.panic-on-edit` | Crashes when a `didChange` inserts text containing `~` |
| `stress.hang-on-cancel` | Stops answering every request once the client sends `$/cancelRequest` |
| `slow.hover` | Waits 250ms before answering `textDocument/hover` |
| `slow.startup` | Waits 250ms before answering `initialize` |

The stress faults break no rule. They fail the way servers fail under
load, by crashing or wedging, and [`lspdev fuzz`](../guides/fuzz.md) is
tested by finding them and shrinking what it sent.

The slow faults break no rule either. They answer correctly, only late,
so every functional test passes while [`lspdev bench`](../guides/bench.md)
exits 50.

The base faults all hang off `textDocument/documentSymbol`, so a test
triggers one by sending that request and the rest of the session stays
correct. The faults that break the frame itself, rather than its answer,
go through a stream wrapper: the handler marks the request id, and the
wrapper rewrites, repeats, or drops the response frame for that id as it is
written.

Each rule family keeps its faults in its own file,
`testdata/servers/lablsp/lab/faults_<family>.go`, and registers them from a
package variable:

```go
var faultHoverByteColumns = register("hover.byte-columns",
	"reports the hover range in UTF-8 bytes whatever position encoding was negotiated")
```

The handler then checks `s.faults.on(faultHoverByteColumns)` at the point
where it would otherwise behave correctly. When a new conformance rule
lands, it brings a fault like this, a test that the well-behaved server
gives no violation, and a test that the fault gives exactly the expected
one.

## Using it from tests

Rule family tests use `internal/conformance/conftest`. It starts the lab
with faults, speaks raw JSON-RPC to it with a conformance engine on the
tap, and records the exit code when the server ends. Raw JSON-RPC lets a
test do what a careful client never would, such as sending a request
before initialize:

```go
r := conftest.Start(t, "3.17", "lifecycle.answer-after-shutdown")
r.Initialize()
r.OpenLab()
r.Shutdown(false)
_, _ = r.DocumentSymbol(0)
r.Exit()
conftest.ExpectOne(t, r.Report(), "LSP-LIFE-003")
```

`r.Full()` runs the longest clean session the lab supports: rich client
capabilities, so the server registers a watcher, reads configuration, and
reports progress; every request it advertises; both resolve requests; a
command that makes it call `workspace/applyEdit`; then an edit, a close,
shutdown, and exit. conftest answers the server's own requests the way a
real client would. Each rule family checks that `Full` gives no violation.

`internal/app/check` runs `lspdev check` against the lab with every
fault, on the two files in `testdata/check/lab`. One of them has a
surrogate pair on its first line and a name after one on its last. Each
fault must fail the check and name the rule it breaks, or be listed as
one a well-behaved client cannot provoke, such as a request before
initialize. A new fault therefore fails that test until it is mapped.

Other tests go one level lower. `internal/testkit` builds the server once per test binary and hands back a
process spec:

```go
link, err := transport.Stdio(t.Context(), testkit.LabSpec(t, "hover.missing-contents"))
```

`go test ./testdata/servers/lablsp/... ./internal/testkit/...` runs the
language's unit tests and the end-to-end checks. Those include a test that
calls every method the server advertises and validates each result against
the 3.17 metaModel in strict mode. `go test ./...` skips `testdata`, so
`internal/testkit` is where CI exercises the server.
