---
description: "Open files and print the diagnostics a language server reports for them."
---

# lspdev diagnostics

```text
lspdev diagnostics [flags] FILE... [-- server argv...]
```

`diagnostics` opens every file, collects the diagnostics the server
reports for each, and prints one line per diagnostic in the
`path:line:col: severity: message [source code]` form compilers use.
Lines and columns start at 1 and count characters.

```bash
lspdev diagnostics main.go util.go -- gopls serve
lspdev diagnostics --pull main.lab -- ./bin/lablsp
```

```text
main.lab:2:13: error: undefined: z [lab undefined]
```

A file with nothing to report prints `main.lab: no diagnostics`.

By default lspdev waits for `textDocument/publishDiagnostics` for version 1
of each file (a push without a version also counts) and counts them as settled once nothing has changed for
`--quiet` and no work-done progress is running. `--pull` asks with
`textDocument/diagnostic` instead. The
[diagnostics guide](../../guides/diagnostics.md) explains settling.

## Flags

`--pull`
:   Ask for diagnostics with `textDocument/diagnostic` rather than waiting
    for pushed ones.

`--quiet DURATION`
:   How long pushed diagnostics must stay unchanged to count as settled.
    Default `250ms`.

`--language ID`
:   The `languageId` for every file. The default is each file's extension.

The [server flags](index.md#server-flags) choose the server.

## JSON

```json
{"ok":true,"command":"diagnostics","result":[{"path":"main.lab","uri":"file:///work/main.lab","source":"push","diagnostics":[{"range":{"start":{"line":1,"character":12},"end":{"line":1,"character":13}},"severity":1,"code":"undefined","source":"lab","message":"undefined: z"}]}]}
```

Each entry keeps the diagnostics as the server sent them, with 0-based
positions in the negotiated encoding. `source` is `push` or `pull`, and a
pull carries its `resultId`.

## Exit classes

| Code | When |
| --- | --- |
| 0 | Diagnostics were collected, whatever their severity |
| 2 | No file, an unreadable file, or bad flags |
| 10 | The server could not be started or the connection dropped |
| 20 | The server answered a pull with an error, or broke the handshake |
| 60 | Pushed diagnostics never settled before the timeout. A server that only answers pulls needs `--pull` |

`diagnostics` reports; it does not judge. Failing a build on an error-level
diagnostic is the job of a [scenario](test.md).
