---
description: "Drive a language server with seeded random sessions of edits, request and cancel storms, stale positions, and huge documents, catch crashes, hangs, and violations, and shrink the session to a reproducer suite."
---

# Fuzz and stress a language server

Suites test what you thought of. `lspdev fuzz` tests what you did not:
an edit that deletes half a line break, a hover at a column that no
longer exists, a dozen requests at once with half of them cancelled,
a file of five thousand lines. It throws random but valid sessions at a
server until one breaks it. Then it cuts that session down to the few
operations that still break it, and writes them as a suite you can run,
read, and keep.

Here it is against lspdev's lab server with a fault that panics when
an edit inserts `~`:

```bash
lspdev fuzz --seed 1 --ext lab -- ./lablsp --fault stress.panic-on-edit
```

```text
fuzzed with seed 1: 1 runs, 37 operations in 2.5s
found a crash in run 0 after 37 operations: the server exited with code 2: panic: lab fault: stress.panic-on-edit: an edit inserted ~
shrunk to 2 operations in 16 runs: wrote fuzz-1.yaml
run it again with --seed 1 --runs 1, or: lspdev test fuzz-1.yaml
```

## What a session does

A run is a session of `--ops` operations, 200 by default, on a fresh
server. Each operation is one of these:

| Operation | What it sends |
| --- | --- |
| Open | `didOpen` for a document, from `--corpus` or generated |
| Change | One incremental `didChange`: a random span replaced by random text, including line breaks and characters of every UTF-8 length |
| Close | `didClose`, so documents keep opening and closing |
| Request | A request the server advertises, at a random position |
| Cancel | A request, then its `$/cancelRequest` straight away |
| Storm | Between 4 and 16 requests at once, with every other one cancelled |
| Stale request | A request at a position from before the document's last change, which may now be past the end of a line or of the document |
| Huge document | A document of 5,000 lines |

The requests are hover, definition, references, completion, document
highlight, signature help, document symbols, folding ranges, semantic
tokens, formatting, code actions, and pulled diagnostics, each only
when the server's capabilities offer it.

Every edit is valid against the document as the server should see it,
and versions count up by one, so a finding is the server's fault and
not the fuzzer's. Positions are counted in the encoding the server
negotiated.

## What counts as a finding

```mermaid
flowchart LR
  op["next operation"] --> send["send it"]
  send --> crash{"server<br/>still there?"}
  crash -->|no| f1["crash"]
  crash -->|yes| hang{"answered within<br/>--deadline?"}
  hang -->|no| f2["hang"]
  hang -->|yes| rule{"rule broken at<br/>--fail-on?"}
  rule -->|yes| f3["violation"]
  rule -->|no| op
  op -. "after the last one" .-> settle{"diagnostics settle<br/>within --settle?"}
  settle -->|no| f4["unsettled"]
```

- **Crash.** The server exits or closes the connection. The finding
  quotes the first `panic:` or `fatal error:` line of its stderr, or
  its last line.
- **Hang.** A request gets no answer within `--deadline`, 5 seconds by
  default, while the server is still running. Cancelled requests do not
  count: a server may drop those.
- **Violation.** The [conformance engine](../reference/conformance-rules.md)
  watches every message, and a rule broken at `--fail-on` or above is a
  finding. `--allow` leaves a rule out. The rules that check positions
  and versions accept an answer about a text the client has just
  changed, because fuzzing edits a document while requests about it are
  in flight.
- **Unsettled.** At the end of a run, diagnostics must stop changing
  for 200 milliseconds within `--settle`. A server that keeps
  publishing never does.

## Seeds

Everything a run sends comes from its seed. Run `n` uses `--seed` plus
`n`, so the report names the seed of the run that found something, and
`--seed S --runs 1` runs exactly that session again. Without `--seed`,
lspdev takes one from the clock and prints it, so any run can be
repeated.

```bash
lspdev fuzz --seed 1 --runs 1 --ext lab -- ./bin/my-server --stdio
```

`--duration` stops lspdev starting new runs, 30 seconds by default.
`--runs` stops it after a number of runs instead. Shrinking is not
counted in either.

## Shrinking

A session that found something is usually mostly noise. lspdev first
drops every operation after the one that showed the finding, then
removes ever smaller chunks of what is left, keeping each cut that
still gives the same kind of finding and, for a violation, the same
rule. This is delta debugging. Each attempt is a whole run on a fresh
server, and `--shrink-runs` caps how many it may spend, 200 by
default.

Operations work on rune offsets that are clamped to the document when
they run, and an operation on a closed document is skipped, so every
cut is still a valid session.

## The reproducer

The shrunk session is written as a [scenario suite](../reference/scenario-format.md),
to `--out` or `fuzz-SEED.yaml`. Every message is a raw `notify` or
`request` step with the params the fuzz run sent, the workspace root
written as `${root_uri}`:

```yaml
cases:
  - name: reproduce the crash
    steps:
      - notify:
          method: textDocument/didOpen
          params:
            textDocument: {languageId: lab, text: "let x = 1\n", uri: "${root_uri}/a.lab", version: 1}
      - notify:
          method: textDocument/didChange
          params:
            contentChanges:
              - range: {end: {character: 9, line: 0}, start: {character: 4, line: 0}}
                text: "~"
            textDocument: {uri: "${root_uri}/a.lab", version: 2}
```

A request the server answered with an error expects that error, so the
suite passes on a fixed server however it treated odd positions
before. A suite cannot cancel a request while it waits for it, so a
cancelled request becomes its `$/cancelRequest` alone. Fix the server,
run `lspdev test fuzz-1.yaml` until it passes, and keep the file next
to your other suites.

## Real documents

Generated documents are a toy language of names, numbers, operators,
and comments, which is enough to shake out position and sync bugs. To
reach a server's parser, give it real files:

```bash
lspdev fuzz --corpus testdata/go --duration 2m -- gopls
```

Each file in `--corpus` is opened by name, its extension sets `--ext`,
and edits mutate it from there.
