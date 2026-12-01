---
description: "How internal/client runs an LSP session: the lifecycle state machine, typed requests, document sync, and the server-to-client requests lspdev answers."
---

# The client session

Every lspdev command that talks to a server goes through
`internal/client`. A `Client` owns one JSON-RPC connection and walks it
through the LSP lifecycle as an explicit state machine. Along the way it
sends a client profile's capabilities, keeps the documents it opened in
an in-memory workspace, and answers the requests the server sends back.

## Lifecycle

```mermaid
stateDiagram-v2
  [*] --> uninitialized
  uninitialized --> initializing: initialize
  initializing --> uninitialized: initialize fails
  initializing --> initialized: initialized
  initialized --> shuttingDown: shutdown
  shuttingDown --> exited: exit
  uninitialized --> exited: exit
  initializing --> exited: exit
  initialized --> exited: exit
  exited --> [*]
```

A step the current state doesn't allow fails with a `*client.StateError`
and sends nothing. The client therefore never sends a second
`initialize`, a request after `shutdown`, or a `didOpen` before
`initialized`. `exit` is allowed from any state because the spec allows
it, and a server that never saw `shutdown` should then exit with code 1.

```go
link, err := transport.Stdio(ctx, spec)
c, err := client.New(link, client.Config{
	Cell:     clientprofile.Cell{Profile: "neovim", Spec: "3.17"},
	RootURI:  "file:///work/project",
	Settings: jsontext.Value(`{"lab":{"strict":true}}`),
})
res, err := c.Start(ctx)          // initialize + initialized
// ... requests ...
err = c.Shutdown(ctx)
status, err := c.Exit(ctx)        // status.Code, status.Known, status.Forced
```

`New` resolves the capabilities before anything is sent, so a bad
profile name or an override that isn't a valid `ClientCapabilities`
fails before the server sees a byte. `Exit` sends `exit`, waits for the
server process until the context ends, then closes the link. The exit
status is `Known` only when lspdev launched the server. It is `Forced`
when the server outlived the context and was killed.

Probes that need to break the lifecycle on purpose, such as sending a
request before `initialize`, use `c.Conn()`, which bypasses the state
machine.

## What `initialize` sends

| Field | Value |
| --- | --- |
| `processId` | lspdev's process id |
| `clientInfo` | `lspdev`, or `Config.ClientName` and `ClientVersion` |
| `rootUri` | `Config.RootURI`, or null |
| `workspaceFolders` | `Config.WorkspaceFolders`, one folder for `RootURI`, or null |
| `capabilities` | the profile trimmed to the spec version, with overrides merged |
| `initializationOptions` | `Config.InitializationOptions`, when set |
| `trace` | `Config.Trace`, default `off` |

The position encoding comes from the server's
`capabilities.positionEncoding`, or UTF-16 when the server leaves it out.
Every position the client computes after that, including document
changes and applied edits, uses that encoding.

## Requests and documents

`Request` is a generic method that decodes the result into a generated
protocol type:

```go
hover, err := c.Request[protocol.Nullable[lsp318.Hover]](ctx, "textDocument/hover", params)
```

A response error comes back as `*jsonrpc.ResponseError`. `DidOpen`,
`DidChange`, `DidSave`, and `DidClose` keep the client's copy of each
document in step with what it tells the server. `DidChange` applies the
change locally, bumps the version, and sends the same change, so the
client and server always agree on the text at each version.

## What the client answers

| Server sends | lspdev does |
| --- | --- |
| `workspace/configuration` | Looks each section up as a dotted path in `Config.Settings`; a missing one answers null |
| `workspace/workspaceFolders` | Returns the configured folders, or null |
| `client/registerCapability` | Records each registration; a duplicate id fails the request |
| `client/unregisterCapability` | Removes them; an unknown id fails the request |
| `window/workDoneProgress/create` | Starts tracking the token; a token still in use fails |
| `$/progress` | Records begin, report, and end for the token |
| `window/showMessageRequest` | Records the prompt and picks `Config.ShowMessageResponse`, or the first action |
| `window/showDocument` | Records the URI and reports success |
| `workspace/applyEdit` | Applies the edit atomically to the workspace, then sends `didChange` for each open document it touched |
| `workspace/*/refresh` | Answers null |
| `textDocument/publishDiagnostics` | Stored in `Diagnostics()`, the [diagnostics store](../guides/diagnostics.md) |
| `window/showMessage`, `window/logMessage`, `$/logTrace`, `telemetry/event` | Recorded in `Messages()` |
| anything else | `MethodNotFound` |

`Registrations()`, `Progress()`, `Messages()`, and `AppliedEdits()`
expose what was recorded. Work-done progress begin and end also reach the
diagnostics store, which holds settling until the work ends.
`PullDiagnostics` and `PullWorkspaceDiagnostics` send the stored result
ids and a partial result token. `$/progress` values for that token go to
the store instead of the progress list. Every notification also reaches
`Config.OnNotification`, which runs in arrival order on the read loop.

## Observing traffic

`Config.Tap` and `c.Observe(fn)` see every frame in both directions, raw
bytes included, together with any framing anomalies. Observers run on
the connection's goroutines and must return quickly. Outgoing and
incoming messages run under the pprof labels `lsp.method` and
`lsp.direction`, so a CPU or goroutine profile shows which LSP method
the time went to.

## Testing

The tests run the client against the
[lab server](lab-server.md) over stdio. They cover a full lifecycle
ending in exit code 0, exit without shutdown ending in code 1, every
illegal transition, the registration, configuration, and progress
traffic the lab sends after `initialized`, `workspace/applyEdit` through
`lab.defineAll`, encoding negotiation per profile, and overrides. A
leak test runs a session to the end and then asks the `goroutineleak`
profile for blocked goroutines in the client, the connection, the
transport, or the process supervisor.
