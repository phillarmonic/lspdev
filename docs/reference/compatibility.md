---
description: "Which LSP versions, transports, and platforms lspdev supports, and what is out of scope."
---

# Compatibility

## LSP versions

| Version | Status |
| --- | --- |
| LSP 3.17 | Supported, the default |
| LSP 3.18 | Supported, chosen per run |
| LSP 3.19 | Out of scope |

Both versions are generated from the official `metaModel.json` published in
the [language-server-protocol](https://github.com/microsoft/language-server-protocol)
repository, vendored at commit `6714b47`. lspdev does not use a third-party
LSP library for message shapes.

3.17 and 3.18 are treated as distinct versions. A rule that only exists in
3.18 never fires on a 3.17 run.

Positions are counted in UTF-16 code units unless the server and client
negotiate a different `positionEncoding`.

## Transports

| Transport | How to use it | Status |
| --- | --- | --- |
| stdio | `lspdev <command> -- <server> [args]` | Supported |
| TCP, connect | `--tcp host:port` connects to a running server | Supported |
| TCP, listen | `--listen` makes lspdev listen and substitutes `{port}` into the server command | Supported |
| Named pipes | | Out of scope |
| Node IPC | | Out of scope |

## Scope

lspdev tests language servers. It does not act as a fake server for testing
LSP clients. The [proxy](../guides/proxy.md) still validates the messages an
editor sends, for shape.

## Platforms

lspdev builds for Linux, macOS, and Windows, and CI runs on all three. It needs Go 1.27 to build from source.
