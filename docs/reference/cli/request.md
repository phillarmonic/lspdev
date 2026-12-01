---
description: "Send one LSP request and print the result."
---

# lspdev request

```text
lspdev request [flags] METHOD [-- server argv...]
```

`request` starts the server, opens the files you name, sends one request,
prints the raw result, and shuts the server down. Use it for any method
that has no dedicated command, such as `textDocument/definition` or
`workspace/symbol`.

```bash
lspdev request textDocument/definition --at main.go:12:8 -- gopls serve
lspdev request textDocument/references --at main.go#use \
  --params '{"context":{"includeDeclaration":false}}' -- gopls serve
lspdev request workspace/symbol --params '{"query":"Handler"}' -- gopls serve
```

```json
{
  "uri": "file:///work/main.lab",
  "range": {
    "start": { "line": 0, "character": 4 },
    "end": { "line": 0, "character": 5 }
  }
}
```

Human mode prints the result indented. JSON mode puts the result under
`result` unchanged: `{"ok":true,"command":"request","result":{...}}`.

## Flags

`--at LOCATION`
:   Open the file the location points into and fill in `textDocument`
    plus `position`, or `textDocument` plus `range` when the location is a
    range. See [locations](#locations).

`--params JSON`
:   The request params. With `--at`, they are merged over what `--at`
    fills in, so any member can be overridden.

`--open FILE`
:   Open this file before the request. Repeat it to open several.

`--language ID`
:   The `languageId` for opened files. The default is the file extension
    without the dot, such as `go` for `main.go`, or `plaintext`.

The [server flags](index.md#server-flags) choose the server.

## Locations

`request`, [`hover`](hover.md), and [`actions`](actions.md) take a
location in one of three forms:

| Form | Meaning |
| --- | --- |
| `FILE:LINE:COL` | A position |
| `FILE:LINE:COL-LINE:COL` | A range |
| `FILE#NAME` | A `{|NAME}` position marker or a `{[NAME}...{NAME]}` range marker in the file |

Lines and columns start at 1, and a column counts characters as an editor
shows them, so `𝄞` is one column. lspdev converts the column to the
position encoding the server negotiated. A marker is stripped from the
text before the file is sent, so the server never sees it. The
[positions guide](../../guides/positions.md) covers markers in depth.

## Exit classes

| Code | When |
| --- | --- |
| 0 | The server answered with a result, `null` included |
| 2 | Bad flags, invalid `--params` JSON, an unreadable file, or a location outside the file |
| 10 | The server could not be started or the connection dropped |
| 20 | The server answered with a JSON-RPC error or broke the handshake |
| 60 | The command timed out |
