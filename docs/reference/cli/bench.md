---
description: "Run a suite or the check battery repeatedly and report percentiles and memory against budgets and a baseline, exiting 50 when over."
---

# lspdev bench

```text
lspdev bench [flags] [SUITE...] [-- server argv...]
```

`bench` runs a workload `--warmup` times unmeasured and `--runs` times
measured, then reports startup time, time to first diagnostics, p50,
p95, and p99 latency per request method, and peak memory. It checks
them against budgets and an optional baseline. The
[performance guide](../../guides/bench.md) explains how to choose
budgets that hold up in CI.

```bash
lspdev bench tests/lsp/hover.yaml -- ./bin/my-server --stdio
lspdev bench --workspace testdata/project --budget startup=2s -- ./bin/my-server
lspdev bench --profile gopls --baseline bench-baseline.json tests/lsp/
```

## Workload

With suite files or directories, bench runs them as
[`lspdev test`](test.md) would. A server after `--`, `--profile`, or
`--tcp` replaces every suite's target. With no suites, bench runs the
[`check`](check.md) probe battery over `--workspace`.

## Flags

`--runs N`
:   Measured runs of the workload. Default `5`.

`--warmup N`
:   Unmeasured runs before them. Default `1`.

`--workspace DIR`
:   The directory check opens files from, for the check workload.
    Default: `--root`, else the current directory.

`--budget METRIC[:STAT]=LIMIT`
:   A budget. Repeatable, and it replaces a suite or profile budget for
    the same metric and statistic. See [Budgets](#budgets).

`--baseline FILE`
:   Compare with a saved result: a file `--save-baseline` wrote, or the
    JSON output of an earlier bench.

`--save-baseline FILE`
:   Write this run's measurements to `FILE`.

`--threshold PERCENT`
:   How much worse than the baseline a metric may be. Default `20`.

`--noise DURATION`
:   Ignore a slowdown smaller than this, whatever its percentage.
    Default `5ms`. For memory the floor is 8MiB.

`--timeout DURATION`
:   Bound the whole run. Default `10m`.

The other [server flags](index.md#server-flags), `--spec` and
`--client` among them, choose the server and how lspdev talks to it.

## Budgets

| Metric | Limit | Statistic |
| --- | --- | --- |
| `startup` | duration | `p95` unless named |
| `first_diagnostics` | duration | `p95` unless named |
| a request method | duration | `p95` unless named |
| `peak_rss` | size: `B`, `KB`, `MB`, `GB`, `KiB`, `MiB`, `GiB` | none |

Name a statistic after a colon: `p50`, `p95`, `p99`, `mean`, `min`, or
`max`. Budgets are read from the profile's `[profiles.NAME.budgets]`
table in [lspdev.toml](../config.md), then each suite's `budgets:`
map, then `--budget` flags, a later one replacing an earlier one.

## Output

Text mode prints one row per metric with its count, p50, p95, p99, and
max, then peak memory, each budget with its verdict, and each
regression.

With `--format json`, the result holds:

| Field | Meaning |
| --- | --- |
| `workload` | `suites` or `check` |
| `runs`, `warmup` | The runs measured and the runs before them |
| `sessions` | Sessions measured |
| `startup`, `firstDiagnostics` | Summaries |
| `methods` | A summary per request method |
| `peakRssBytes` | Peak memory, left out when not recorded |
| `budgets` | Each budget: `metric`, `stat`, `source`, `limit`, `actual`, `measured`, `exceeded` |
| `regressions` | Each regression: `metric`, `stat`, `baseline`, `actual`, `change` |
| `workloadFailures` | Measured runs whose tests or checks failed |
| `baseline` | The baseline file, when given |

A summary is `{"count", "minMs", "meanMs", "p50Ms", "p95Ms", "p99Ms", "maxMs"}`.
Percentiles use the nearest-rank method, so each is a time that was
measured. Budget and regression values are milliseconds, or bytes for
`peak_rss`.

## Exit classes

| Code | When |
| --- | --- |
| 0 | Every budget held and nothing regressed |
| 2 | Bad flags, budgets, suites, or baseline file |
| 10 | The server could not be started or reached |
| 50 | A budget was exceeded or a metric regressed |
| 60 | The run timed out before every run finished |
| 70 | Internal error |
