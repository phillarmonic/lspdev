---
description: "Sit between an editor and a language server, pass bytes through untouched, record the session, and report violations on stderr."
---

# Check a server while you use it

Scenarios and `lspdev check` test a server against sessions lspdev makes
up. Your editor makes the sessions that matter: the documents you
really edit, at the speed you really type, with the capabilities your
editor really sends. `lspdev proxy` lets you watch those. You point
the editor at lspdev instead of at the server, and lspdev starts the
server behind it:

```bash
lspdev proxy --record session.jsonl -- ./bin/my-server --stdio
```

The editor cannot tell the difference. Every byte it sends reaches the
server unchanged, and every byte the server sends comes back unchanged,
including frames that do not parse. lspdev reads a copy of each frame
on the way through, records it, and runs the
[conformance rules](../reference/conformance-rules.md) over it.

```mermaid
flowchart LR
  editor["editor"] -- "stdin" --> proxy["lspdev proxy"]
  proxy -- "stdin" --> server["language server"]
  server -- "stdout" --> proxy
  proxy -- "stdout" --> editor
  proxy -. "violations" .-> stderr["stderr or --report"]
  proxy -. "every frame" .-> rec["--record file"]
```

## What you see

Stdout belongs to the editor, so lspdev never writes there. A violation
goes to stderr the moment it is found, and so does a one-line summary
when the session ends:

```text
lspdev proxy: info LSP-SEM-008 textDocument/hover (server): the hover range 0:4-0:5 does not contain the hovered position 1:8
  https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#textDocument_hover
lspdev proxy: 15 messages, 0 errors, 0 warnings, 1 info; recorded
```

Most editors keep a language server's stderr in a log: the "Output"
panel in VS Code, `:LspLog` in Neovim, the language server log in Zed.
To read violations somewhere else, give `--report`. It gets one JSON
object per line as each violation is found, the same fields
`lspdev check --format json` prints:

```bash
lspdev proxy --report /tmp/lsp-violations.jsonl -- ./bin/my-server --stdio
tail -f /tmp/lsp-violations.jsonl
```

## Whose mistakes count

lspdev tests servers. It judges everything the server sends with every
rule. What the editor sends is only checked for shape: frames, the
JSON-RPC envelope, and the metaModel. An editor that never answers a
server request, or sends a request before `initialize`, is not
reported. A malformed message from the editor is, since the server
was right to struggle with it.

## Recording

`--record FILE` writes the session in the
[recording format](../reference/recording-format.md) as it happens,
one line per frame, so a crash keeps everything up to the crash. With
`--redact`, document text is masked as it is written, and every
position in the recording stays valid. A redacted recording of real
work can go into a bug report.

If the file stops accepting writes, say because the disk is full,
lspdev says so on stderr and stops recording. The session goes on.

## Setting up your editor

Use absolute paths. An editor starts the server from a directory you
do not choose, so a relative `--record` path lands somewhere you will
not look.

When an editor takes a server command but not its arguments, wrap the
command in a script and point the editor at the script:

```bash title="~/bin/my-server-proxied"
#!/bin/sh
exec lspdev proxy --record "$HOME/lsp/session-$(date +%s).jsonl" -- /path/to/my-server --stdio "$@"
```

### VS Code

VS Code has no setting of its own for a server command: each language
extension has one, usually called something like `server.path`. Point
it at the wrapper script:

```json title="settings.json"
{
  "mylang.server.path": "/home/me/bin/my-server-proxied"
}
```

Reload the window. Violations show up in the extension's channel in
the Output panel.

### Neovim

```lua title="init.lua"
vim.lsp.config("mylang", {
  cmd = {
    "lspdev", "proxy",
    "--record", vim.fn.expand("~/lsp/session.jsonl"),
    "--", "/path/to/my-server", "--stdio",
  },
  filetypes = { "mylang" },
})
vim.lsp.enable("mylang")
```

`:LspLog` shows the violations.

### Zed

```json title="settings.json"
{
  "lsp": {
    "my-server": {
      "binary": {
        "path": "lspdev",
        "arguments": ["proxy", "--record", "/home/me/lsp/session.jsonl", "--", "/path/to/my-server", "--stdio"]
      }
    }
  }
}
```

Open the language server log from the command palette with
`dev: open language server logs`.

### JetBrains IDEs

With the [LSP4IJ](https://github.com/redhat-developer/lsp4ij) plugin,
add a language server under *Settings → Languages & Frameworks →
Language Servers* and set its command:

```text
lspdev proxy --record /home/me/lsp/session.jsonl -- /path/to/my-server --stdio
```

LSP4IJ's *Language Servers* tool window shows the server's stderr, and
its trace view shows the same traffic lspdev records.

## TCP servers

A server that listens on a port works too. The editor still talks to
lspdev over stdio:

```bash
lspdev proxy --tcp 127.0.0.1:9257 -- ./bin/my-server --port 9257
lspdev proxy --listen -- ./bin/my-server --connect 127.0.0.1:{port}
```

## How it ends

The session ends when the server closes its side, usually because the
editor sent `exit`. When the editor hangs up first, the server gets
`--exit-grace` (2 seconds by default) to exit on its own before lspdev
stops it. Either way, nothing lspdev started is left running.

A server that goes away before the editor sent `exit` has crashed, as
far as the editor is concerned. lspdev says so and exits 10. Error-level
violations make it exit 20. Editors rarely look at the exit code, but
a script that replays an editor session through the proxy can.

## Next

- [`lspdev proxy`](../reference/cli/proxy.md) lists every flag.
- [Recordings](recordings.md) turns a recording into a scenario or
  replays it against a new build.
