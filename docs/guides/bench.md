---
description: "Measure startup, first diagnostics, per-method latency percentiles, and peak memory, and fail CI when a budget is exceeded or a baseline regresses."
---

# Set performance budgets for a language server

A language server can pass every test and still feel broken, because
hover takes half a second or the server needs a gigabyte to open a small
project. `lspdev bench` runs a workload several times and measures four
things:

- **Startup**: from starting the server to the `initialize` answer.
- **First diagnostics**: from the first `didOpen` to the first
  `publishDiagnostics`.
- **Latency per method**: p50, p95, and p99 for every request method
  the workload sent.
- **Peak memory**: the largest resident set any server process reached.

It checks them against your budgets and, if you give one, against a
baseline from an earlier run. Anything over a budget, or worse than the
baseline, exits with class 50, so a CI job can stop a slow change the
same way it stops a broken one.

## Pick a workload

Bench measures whatever a workload sends. Give it scenario suites, and it
runs them:

```bash
lspdev bench tests/lsp/hover.yaml -- ./bin/my-server --stdio
```

Give it none, and it runs the [check](check.md) probe battery over a
workspace, which needs no authoring and touches most methods a server
offers:

```bash
lspdev bench --workspace testdata/project -- ./bin/my-server --stdio
```

Suites are the better choice for budgets you mean to keep, because you
choose what is measured. A suite measures the requests a user makes; a
check run also measures probes no editor would send.

## Runs and warmup

The workload runs once to warm up, without being measured, and then
five times for the numbers (`--warmup` and `--runs` change both). Each
run starts fresh servers, so startup is measured once per session and
the percentiles come from every request across all runs.

```text
$ lspdev bench --runs 3 --workspace testdata/check/lab --budget textDocument/hover=100ms -- ./lablsp --fault slow.hover
check workload: 3 runs after 1 warmup, 3 sessions
  startup                                   3  p50    6.7ms  p95   6.93ms  p99   6.93ms  max   6.93ms
  first diagnostics                         3  p50    130µs  p95    170µs  p99    170µs  max    170µs
  textDocument/completion                  30  p50    160µs  p95    600µs  p99    630µs  max    630µs
  textDocument/hover                       30  p50 252.29ms  p95 252.86ms  p99 252.94ms  max 252.94ms
  ...
  peak memory 8.2 MiB
budget textDocument/hover p95: 252.86ms, limit 100.00ms: OVER
lspdev: over budget: textDocument/hover p95
```

That run is against lspdev's lab server with a fault that holds every
hover back by 250ms. The workload's tests pass, and bench fails.

Bench does not judge correctness. A run whose tests fail still counts,
and the report says how many did, but only a server that cannot be
started or reached stops bench early.

## Budgets

A budget names a metric, optionally a statistic, and a limit:

| Key | Limit |
| --- | --- |
| `startup` | A duration, such as `2s` |
| `first_diagnostics` | A duration |
| a method, such as `textDocument/hover` | A duration |
| `peak_rss` | A size, such as `512MiB` or `1GB` |

A time budget limits the p95 unless the key names another statistic
after a colon: `p50`, `p95`, `p99`, `mean`, `min`, or `max`, as in
`textDocument/completion:p99`. A budget for a method the workload never
sent is reported as not measured and does not fail.

Budgets come from three places, and a later one replaces an earlier one
for the same metric and statistic:

1. The profile, in a `[profiles.NAME.budgets]` table of
   [lspdev.toml](../reference/config.md).
2. Each suite's `budgets:` map.
3. `--budget METRIC[:STAT]=LIMIT` flags.

```yaml
# tests/lsp/hover.yaml
budgets:
  textDocument/hover: 100ms
  startup:p99: 2s
  peak_rss: 512MiB
```

`lspdev test` ignores a suite's budgets, so one file both checks what
hover says and how fast it says it.

## Baselines

Budgets catch a server that is slow. A baseline catches one that got
slower. Save a run, then compare later runs with it:

```bash
lspdev bench --save-baseline bench-baseline.json tests/lsp/*.yaml -- ./bin/my-server
lspdev bench --baseline bench-baseline.json tests/lsp/*.yaml -- ./bin/my-server
```

Bench compares the p95 of startup, first diagnostics, and every method
both runs measured, and peak memory when both recorded it. A metric
regresses only when it is worse by more than `--threshold` percent, 20
by default, **and** by more than `--noise`, 5ms by default, or 8MiB for
memory. A request that goes from 0.4ms to 0.6ms is 50% slower and
still noise. `--baseline` also reads the JSON output of an earlier
bench, so a CI artifact can be the baseline.

```mermaid
flowchart LR
  w["workload<br/>warmup + runs"] --> m["percentiles<br/>and peak memory"]
  m --> b{"over a<br/>budget?"}
  m --> r{"worse than baseline<br/>by threshold and noise?"}
  b -->|yes| x["exit 50"]
  r -->|yes| x
  b -->|no| ok["exit 0"]
  r -->|no| ok
```

## Noise in CI

Shared CI machines are noisy. A few habits keep bench from crying wolf:

- Budget the p95, not the max. One slow garbage collection should not
  fail a build.
- Raise `--runs` until the p95 stops moving between runs. More samples
  cost time, not accuracy.
- Keep the baseline from the same kind of machine that compares with
  it. A baseline from a laptop says little about a CI runner.
- Leave headroom in budgets. A budget is a line the server should never
  get near, not its current speed.

## Memory

Peak memory comes from the operating system's record of a process
after it exits: `ru_maxrss` on Linux, macOS, and the BSDs. That covers
the whole session, including a spike between samples that polling would
miss. Windows does not keep the figure after exit, and neither does a
server lspdev reached over `--tcp` without starting it, so the report
leaves memory out there and a `peak_rss` budget reports not measured.
