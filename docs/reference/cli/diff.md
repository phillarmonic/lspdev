---
description: "Compare an interface snapshot with another snapshot or a live server, classify every change, and exit 40 when one reaches --fail-on."
---

# lspdev diff

```text
lspdev diff [flags] BASE [HEAD]
lspdev diff [flags] BASE -- server argv...
```

`diff` compares a baseline [snapshot](../snapshot-format.md) with a
second one, or with a snapshot it takes from a live server. It
classifies every difference and exits 40 when any reaches `--fail-on`.

```bash
lspdev diff lsp.snapshot.json -- ./bin/my-server --stdio
lspdev diff old.json new.json
lspdev diff --fail-on breaking lsp.snapshot.json --profile my-server
lspdev --format json diff lsp.snapshot.json -- ./bin/my-server --stdio
```

```text
lsp.snapshot.json -> live server: changed
! breaking  removal  /capabilities/hoverProvider  was true
    the server no longer offers this
1 change, 1 failing, 0 ignored
lspdev: 1 interface change at or above additive
```

Each line names the change's severity, its category, and the JSON
pointer of what changed. A `!` marks the changes that fail the run.
Against a live server, the snapshot is taken as the baseline's LSP
version and client profile unless `--spec` or `--client` say otherwise.

## How changes are classified

| Change | Severity |
| --- | --- |
| A capability, option, or registration removed; `true` to `false` | breaking |
| An entry removed from a set, such as a trigger character or command | breaking |
| An ordered list changed, such as the semantic token legend | breaking |
| Any other value changed, such as the sync kind or position encoding | breaking |
| A capability, option, or registration added; `false` to `true` | additive |
| An entry added to a set | additive |
| `serverInfo.name` changed; a member set to `false` added or removed | metadata |
| The snapshots were taken as different LSP versions or client profiles | unknown |

A provider given as `true` is treated as the same provider with default
options, so `hoverProvider: true` becoming `{"workDoneProgress": true}`
is an additive change, not a replacement. `serverInfo.version` changes
on every release, so it is ignored unless you pass `--server-version`.

[Snapshots and diffs](../../guides/snapshots-and-diffs.md) explains how
to choose a policy.

## Incomplete snapshots

When either snapshot is incomplete, a registration may be missing from
it, so no difference can be trusted. The verdict is `indeterminate` and
the command exits 60, even when it lists changes.

## Flags

`--fail-on metadata|additive|breaking`
:   The least severity that fails. Default `additive`: any new or removed
    capability fails, so the snapshot gets updated with the change that
    made it. `unknown` changes always fail.

`--ignore POINTER`
:   Changes at this JSON pointer, or under it, are listed as ignored and
    never fail. Repeatable. Escape a `/` inside a method name as `~1`:
    `/registrations/workspace~1didChangeWatchedFiles`.

`--server-version`
:   Also compare `serverInfo.version`.

`--quiet`, `--settle-timeout`
:   Settle a live server as [`lspdev snapshot`](snapshot.md) does.

`--client`, `--spec`, `--profile`, `--tcp`, `--config`, `--root`, `--settings`, `--timeout`
:   Choose and reach the live server.

## Output

JSON carries the verdict, every change, the failing ones, and the
ignored ones, on success and on failure alike:

```json
{"ok":false,"command":"diff","error":"1 interface change at or above breaking","class":"interface_change","exit_code":40,"result":{"base":"lsp.snapshot.json","head":"live server","verdict":"changed","changes":[{"before":true,"path":"/capabilities/hoverProvider","category":"removal","severity":"breaking","rationale":"the server no longer offers this"}],"failing":[...],"ignored":[]}}
```

## Exit classes

| Code | When |
| --- | --- |
| 0 | No change reached `--fail-on` |
| 2 | Bad flags, or a file that is not a snapshot of this schema version |
| 10 | The live server could not be started or reached |
| 40 | A change reached `--fail-on` |
| 60 | A snapshot is incomplete, so the comparison is indeterminate |
