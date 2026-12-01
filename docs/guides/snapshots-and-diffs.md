---
description: "Record a language server's advertised interface in a committed snapshot, and fail CI when a build adds or removes a capability."
---

# Snapshot capabilities and diff them

Editors decide what to offer from what your server advertises. If a
build drops `hoverProvider`, hover goes quiet in every editor, and no
test that calls hover directly will notice the capability is gone: they
fail later, or they were skipped. A snapshot makes the advertised
interface a file in the repository, and `lspdev diff` fails when it
changes without the file changing too.

```mermaid
flowchart LR
  build["build the server"] --> diff["lspdev diff<br/>lsp.snapshot.json"]
  diff -->|equal| pass["exit 0"]
  diff -->|"change at or above --fail-on"| fail["exit 40"]
  fail --> review["intended?<br/>lspdev snapshot --out"]
  review --> commit["commit the new snapshot<br/>with the change"]
```

## Take the first snapshot

```bash
lspdev snapshot --out lsp.snapshot.json -- ./bin/my-server --stdio
git add lsp.snapshot.json
```

lspdev initializes the server as the `vscode` profile under LSP 3.17,
waits for it to go quiet so the capabilities it registers late are
there, and writes the [snapshot](../reference/snapshot-format.md). Run
it twice and the two files are byte-identical.

Servers advertise different things to different clients. If you support
an editor that sends less, snapshot that profile too:

```bash
lspdev snapshot --client minimal --out lsp.minimal.json -- ./bin/my-server --stdio
```

## Check every build

```bash
lspdev diff lsp.snapshot.json -- ./bin/my-server --stdio
```

The live snapshot is taken as the baseline's profile and LSP version.
When something changed:

```text
lsp.snapshot.json -> live server: changed
! breaking  removal  /capabilities/hoverProvider  was true
    the server no longer offers this
1 change, 1 failing, 0 ignored
lspdev: 1 interface change at or above additive
```

The exit code is 40. If the change was intended, write the snapshot
again and commit it with the code that changed it, so a reviewer sees
both in one pull request.

## Choose a policy

Each change gets a severity. The
[diff reference](../reference/cli/diff.md#how-changes-are-classified)
lists the rules. In short:

- **breaking** takes something away or changes its meaning: a removed
  provider, a lost trigger character, a reordered token legend, a new
  sync kind.
- **additive** gives clients more: a new provider, a new command, a new
  option.
- **metadata** changes nothing a client relies on, such as the server's
  name.
- **unknown** cannot be judged, such as comparing snapshots of two
  client profiles. Unknown changes always fail.

`--fail-on` picks the least severity that fails. The default,
`additive`, keeps the snapshot in step with every interface change.
`--fail-on breaking` lets new features land without touching the
snapshot and stops only what could break an editor.

Some parts of an interface move on purpose, such as an `experimental`
object. `--ignore` takes a JSON pointer, and changes at it or under it
are listed but never fail:

```bash
lspdev diff --ignore /capabilities/experimental lsp.snapshot.json -- ./bin/my-server --stdio
```

`serverInfo.version` changes with every release, so it is not compared
unless you pass `--server-version`.

## Slow servers

A server that registers capabilities a while after `initialized` needs
time to settle. lspdev waits until the server has sent nothing for
`--quiet` (300ms by default), up to `--settle-timeout` (5s). A server
that never goes quiet gives an incomplete snapshot, and both commands
exit 60. An incomplete capture never overwrites an existing baseline,
and a diff against one is `indeterminate`, since a missing registration
might only be late.

If your server indexes for a long time and logs as it goes, raise
`--settle-timeout`, or lower `--quiet` when its messages are frequent
but the registrations come early.

## Lock the interface in a suite

A [scenario](testing.md) can take a snapshot too. The `snapshot` step
records the interface as the case sees it, in the same form, and a
golden assertion holds it:

```yaml
cases:
  - name: the interface is unchanged
    steps:
      - diagnostics: {doc: main.lab, mode: pull}
      - snapshot: {}
        assert:
          - golden: lsp.snapshot.json
```

The step does not wait for the server to settle. Run it after a step
that gives the server time, such as pulling diagnostics.

## Next

- [`lspdev snapshot`](../reference/cli/snapshot.md) and
  [`lspdev diff`](../reference/cli/diff.md) list every flag.
- [GitHub Actions](github-actions.md) runs the diff in CI.
