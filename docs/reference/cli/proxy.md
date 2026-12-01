---
description: "Pass an editor's LSP session through to a server byte for byte, record it, and report conformance violations on stderr or to a file."
---

# lspdev proxy

```text
lspdev proxy [flags] -- server argv...
```

`proxy` is what an editor launches in place of its language server. It
starts the server, or connects to it, and forwards every byte between
the two unchanged, in both directions. On the way through, it records
each frame and runs the conformance rules over it. The
[proxy guide](../../guides/proxy.md) shows how to set up VS Code,
Neovim, Zed, and JetBrains IDEs.

```bash
lspdev proxy -- ./bin/my-server --stdio
lspdev proxy --record session.jsonl --redact -- ./bin/my-server --stdio
lspdev proxy --report violations.jsonl --spec 3.18 -- ./bin/my-server --stdio
lspdev proxy --tcp 127.0.0.1:9257 -- ./bin/my-server --port 9257
```

Stdout carries the server's frames to the editor, so `proxy` never
writes anything else there, not even in `--format json` mode. Its own
messages and violations go to stderr.

## What it checks

Every message from the server is judged by every rule for `--spec`.
Messages from the editor are judged only for shape: framing, the
JSON-RPC envelope (LSP-BASE-001, 002, and 005), and the metaModel
(LSP-SHAPE). Rules about behaviour, such as answering every request,
apply to the server alone.

## Flags

`--record FILE`
:   Write the session to `FILE` in the
    [recording format](../recording-format.md), one line per frame as it
    crosses. A recording stops, with a message on stderr, if a write
    fails; the session does not.

`--redact`
:   Mask document text in the recording. Every masked character keeps
    its width in every position encoding, so ranges stay valid.

`--report FILE`
:   Write violations to `FILE` as JSON lines, one per violation as it is
    found, instead of to stderr.

`--spec VERSION`
:   The LSP version to judge against: `3.17` (default) or `3.18`.

`--allow RULE`
:   Count a rule's violations as suppressed. Repeatable.

`--strict`
:   Treat members the metaModel does not declare as errors.

`--exit-grace DURATION`
:   How long the server gets to exit by itself after the editor hangs
    up, before lspdev stops it. Default `2s`.

`--tcp HOST:PORT`, `--listen`
:   Reach the server over TCP instead of stdio, as every server command
    does. The editor still talks to lspdev over stdio.

## Exit classes

| Code | When |
| --- | --- |
| 0 | The session ended with no error-level violation |
| 2 | Bad flags, or a recording or report file that cannot be created |
| 10 | The server could not be started or reached, or went away before the editor sent `exit` |
| 20 | The server broke an error-level rule |
| 70 | A recording write failed, so the recording is incomplete |
