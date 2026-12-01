---
description: "Print the hover a language server returns at a position."
---

# lspdev hover

```text
lspdev hover [flags] LOCATION [-- server argv...]
```

`hover` opens the file, sends `textDocument/hover` at the
[location](request.md#locations), and prints the hover contents as text.
Markdown is printed as the server wrote it. A list of marked strings is
joined with blank lines, and a marked string with a language becomes a
fenced block.

```bash
lspdev hover main.go:12:8 -- gopls serve
lspdev hover 'main.lab#use' -- ./bin/lablsp
```

````text
```lab
let x = 1
```
````

When the server answers `null`, `hover` prints `no hover` and still exits
0. Asserting that a hover exists is the job of a [scenario](test.md).

## Flags

`--language ID`
:   The `languageId` for the file. The default is the file extension.

The [server flags](index.md#server-flags) choose the server.

## JSON

```json
{"ok":true,"command":"hover","result":{"range":{"start":{"line":1,"character":8},"end":{"line":1,"character":9}},"raw":{"contents":{"kind":"markdown","value":"```lab\nlet x = 1\n```"},"range":{"start":{"line":1,"character":8},"end":{"line":1,"character":9}}},"text":"```lab\nlet x = 1\n```","found":true}}
```

`raw` is the result as the server sent it, and `range` is in the
negotiated encoding, 0-based, as on the wire.

## Exit classes

| Code | When |
| --- | --- |
| 0 | The server answered with a hover or `null` |
| 2 | A bad location, an unreadable file, or bad flags |
| 10 | The server could not be started or the connection dropped |
| 20 | The result is not a `Hover`, or the server answered with an error |
| 60 | The command timed out |
