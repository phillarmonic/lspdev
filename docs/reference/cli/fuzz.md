---
description: "Fuzz a server with seeded random sessions, detect crashes, hangs, violations, and unsettled diagnostics, and write a shrunk reproducer suite."
---

# lspdev fuzz

```text
lspdev fuzz [flags] [-- server argv...]
```

`fuzz` runs random sessions against a server, each on a fresh process,
until one crashes it, hangs it, makes it break a conformance rule, or
leaves its diagnostics changing. It then shrinks that session and
writes it as a scenario suite. The [fuzzing guide](../../guides/fuzz.md)
describes the operations and how shrinking works.

```bash
lspdev fuzz --ext lab -- ./bin/my-server --stdio
lspdev fuzz --seed 1 --runs 1 --ext lab -- ./bin/my-server --stdio
lspdev fuzz --corpus testdata/go --duration 5m --fail-on warning -- gopls
```

## Flags

`--seed N`
:   The first run's seed; run `n` uses `N + n`. Default: taken from the
    clock and printed.

`--duration DURATION`
:   Start no run after this long. Default `30s`. Shrinking is not
    counted.

`--runs N`
:   Stop after this many runs.

`--ops N`
:   Operations in one run. Default `200`.

`--deadline DURATION`
:   How long a request may go unanswered before it is a hang. Default
    `5s`.

`--settle DURATION`
:   How long diagnostics get to settle at the end of a run. Default `2s`.

`--fail-on SEVERITY`
:   The least severe violation that is a finding: `error` (default),
    `warning`, or `info`.

`--allow RULE`
:   Never count this rule as a finding. Repeatable.

`--ext EXT`, `--language-id ID`, `--corpus DIR`
:   The documents: their extension (default: the corpus's, else `txt`),
    the `languageId` sent for them (default: the extension), and a
    directory of real documents to open instead of generated ones.

`--out FILE`
:   Where to write the reproducer. Default `fuzz-SEED.yaml`, with the
    seed of the run that found it. An existing file is never replaced.

`--shrink-runs N`
:   How many runs shrinking may spend. Default `200`.

The [server flags](index.md#server-flags) choose the server. `--spec`
and `--client` pick the LSP version and the client profile, and the
reproducer runs with the same ones.

## Output

```text
$ lspdev fuzz --seed 7 --deadline 1s --ext lab -- ./lablsp --fault stress.hang-on-cancel
fuzzed with seed 7: 1 runs, 28 operations in 13.5s
found a hang in run 0 after 28 operations: textDocument/foldingRange got no answer within 1s
shrunk to 3 operations in 17 runs: wrote fuzz-7.yaml
run it again with --seed 7 --runs 1, or: lspdev test fuzz-7.yaml
```

With `--format json`, the result has `seed`, `runs`, `ops`,
`elapsedMs`, and, when something was found, `reproducer` and `finding`.
The finding holds `kind` (`crash`, `hang`, `violation`, or
`unsettled`), `detail`, `rule` for a violation, `seed` and `run` of the
run that found it, `found` (its length then), `ops` (the shrunk
session), `op` (the operation that showed it), `encoding`, and
`shrinkRuns`.

## Exit classes

| Code | When |
| --- | --- |
| 0 | Nothing was found |
| 2 | Bad flags, an unreadable corpus, or a reproducer file that already exists |
| 10 | The server could not be started or reached |
| 20 | A run broke a conformance rule at `--fail-on` or above |
| 30 | A run crashed or hung the server, or its diagnostics never settled |
| 70 | The reproducer could not be written |
