---
description: "Write a deterministic snapshot of a language server's advertised interface: capabilities, settled registrations, token legend, commands, and trigger characters."
---

# lspdev snapshot

```text
lspdev snapshot [flags] [-- server argv...]
```

`snapshot` starts the server, runs `initialize` and `initialized`, waits
for the server to settle, and writes what it advertises as a
[snapshot](../snapshot-format.md): the capabilities object, every
dynamic registration, the server's name, and the position encoding it
chose. The semantic token legend, the commands, and the trigger
characters are all in the capabilities. Then it shuts the server down.

```bash
lspdev snapshot -- ./bin/my-server --stdio > lsp.snapshot.json
lspdev snapshot --out lsp.snapshot.json -- ./bin/my-server --stdio
lspdev snapshot --client neovim --spec 3.18 --out neovim.json --profile my-server
```

Two snapshots of the same server are byte-identical: members are
sorted, arrays whose order means nothing (trigger characters, commands,
code action kinds, watchers) are sorted, and registration ids, which
servers make up, are left out. So the file can be committed, and
[`lspdev diff`](diff.md) compares it with the next build.

## Settling

Many servers register capabilities after `initialized`, with
`client/registerCapability`. A snapshot taken too early misses them, so
lspdev waits until the server has sent nothing for `--quiet`. A server
that is still talking after `--settle-timeout` gives an incomplete
snapshot, marked with the reason `registrations_unsettled`, and the
command exits 60.

```mermaid
flowchart LR
  init["initialize, initialized"] --> wait{"quiet for --quiet?"}
  wait -->|yes| write["write the snapshot"]
  wait -->|"not by --settle-timeout"| inc["incomplete snapshot, exit 60"]
```

With `--out`, an incomplete capture never replaces a file that already
exists, so a baseline in the repository survives a slow run. A new file
is written either way, marked incomplete. The file is written to a
temporary name and renamed into place.

## Flags

`--out FILE`
:   Write the snapshot here instead of stdout.

`--quiet DURATION`
:   How long the server must send nothing before its registrations count
    as settled. Default `300ms`.

`--settle-timeout DURATION`
:   Give up waiting after this long and mark the snapshot incomplete.
    Default `5s`.

`--client PROFILE`, `--spec VERSION`
:   The [client profile](../../guides/client-profiles.md) and LSP version
    to snapshot as. Servers answer each client differently, so a snapshot
    records both. Default `vscode` and `3.17`.

`--profile NAME`, `--tcp HOST:PORT`, `--config FILE`, `--root DIR`, `--settings JSON`, `--timeout DURATION`
:   Choose and reach the server as every server command does.

## Exit classes

| Code | When |
| --- | --- |
| 0 | The snapshot was written |
| 2 | Bad flags |
| 10 | The server could not be started or reached |
| 20 | The server broke the lifecycle |
| 60 | The server never settled, so the snapshot is incomplete |
| 70 | The file could not be written |
