---
description: "Send a recording's client messages to a server again, with fresh ids, and report every answer that differs from the recorded one by value."
---

# lspdev replay

```text
lspdev replay [flags] RECORDING [-- server argv...]
```

`replay` drives a server through a [recording](../recording-format.md)
again. It sends every message the editor sent, in the recorded order,
with its own request ids, and answers the server's requests with the
editor's recorded answers. Then it compares each answer with the
recorded one. The [recordings guide](../../guides/recordings.md) shows
where replay fits.

```bash
lspdev replay session.jsonl -- ./bin/my-server --stdio
lspdev replay --root ~/src/project session.jsonl -- ./bin/my-server --stdio
lspdev replay --ignore '$.items[*].sortText' session.jsonl
```

With no server after `--`, and no `--profile`, `--config`, or `--tcp`,
replay starts the command the recording's header names.

## How answers are compared

Answers are compared as JSON values, so member order and number
spelling never matter. Before comparing, replay leaves out the paths a
server may change from run to run: `data` on a result, its elements, or
its `items`, and `resultId` on a result or its `items`. `--ignore` adds
more.

Each difference has the request's `seq` in the recording, its `method`,
a JSON pointer `path` into the result, and the `recorded` and `live`
values. A value one side does not have is left out. An error on either
side is compared by code only, as a difference at `/error`.

Replay skips `$/cancelRequest` and any request the recording never saw
answered, and lists them under `skipped`.

## Flags

`--root DIR`
:   Send this directory as the workspace root, in place of the recorded
    one, in every message and every expected answer.

`--ignore PATH`
:   A JSON path, as [assertions](../assertions.md#paths) write them, left
    out of both answers. Repeatable.

`--request-timeout DURATION`
:   How long each request may take. Default `10s`.

`--profile NAME`, `--config FILE`, `--tcp HOST:PORT`, `--listen`
:   Reach the server as the other [server commands](index.md#server-flags)
    do. The recorded `initialize` decides the capabilities, so there is
    no `--spec` or `--client`.

## Output

```text
sent 17 messages, compared 12 answers: 1 differences
  message 5 textDocument/hover /range/start/character: recorded 8, live 0
```

With `--format json`, the result is
`{"skipped": [...], "differences": [{"recorded", "live", "method", "path", "seq"}], "sent": N, "compared": N}`,
in the failure envelope when anything differs.

## Exit classes

| Code | When |
| --- | --- |
| 0 | Every answer matched |
| 2 | Bad flags, or a file that is not a recording |
| 10 | The server could not be started or reached |
| 30 | At least one answer differs from the recording |
| 60 | The replay stopped early, such as a request the server never answered |
