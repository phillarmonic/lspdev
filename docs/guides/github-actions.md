---
description: "Install lspdev in CI and gate pull requests on conformance checks and scenarios."
---

# Run lspdev in GitHub Actions

This guide installs a pinned lspdev in a workflow and fails the job on
conformance violations, failed scenarios, interface changes, or budget
regressions. Every gate is an [exit class](../reference/cli/index.md#exit-classes),
so the workflow never parses output.

## A complete workflow

```yaml title=".github/workflows/lsp.yml"
name: LSP

on:
  pull_request:
  push:
    branches: [main]

permissions:
  contents: read
  security-events: write   # only for the SARIF upload

jobs:
  lspdev:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v6
        with:
          go-version: "1.27"

      - name: Install lspdev
        run: go install github.com/phillarmonic/lspdev/cmd/lspdev@v0.2.1

      - name: Build the server
        run: go build -o bin/my-server ./cmd/my-server

      - name: Conformance
        run: lspdev check --workspace testdata/examples --format sarif -- ./bin/my-server > lsp.sarif

      - name: Upload conformance findings
        if: always()
        uses: github/codeql-action/upload-sarif@v4
        with:
          sarif_file: lsp.sarif

      - name: Scenarios
        run: lspdev test --junit junit.xml suites/ -- ./bin/my-server

      - name: Interface
        run: lspdev diff testdata/lsp/baseline.json -- ./bin/my-server
```

Replace `v0.2.1` with the version you tested against. Pinning means a new
lspdev release, which may add rules, never turns a green build red on its own;
upgrade on purpose and read the changelog.

## Install from a release archive

Each release attaches six checksummed archives, one per OS and architecture.
[`phillarmonic/setup-lspdev`](https://github.com/phillarmonic/setup-lspdev) is
planned to install one, verify it against `SHA256SUMS`, and put it on `PATH`.
Until it ships, download and check the archive by hand:

```yaml
      - name: Install lspdev
        run: |
          version=0.2.1
          archive=lspdev_${version}_linux_amd64.tar.gz
          base=https://github.com/phillarmonic/lspdev/releases/download/v${version}
          curl -fsSLO "$base/$archive" -O "$base/SHA256SUMS"
          sha256sum -c SHA256SUMS --ignore-missing
          tar -xzf "$archive"
          sudo install -m 0755 lspdev /usr/local/bin/lspdev
```

`go install` in the workflow above stays the simplest option while the action
does not exist, because it needs no download host and follows `go.sum`.

## What fails the job

| Step | Exit | When |
| --- | --- | --- |
| Conformance | 20 | A violation at or above `--fail-on` (default `error`) |
| Scenarios | 30 | A scenario expectation failed |
| Interface | 40 | The advertised interface differs from the snapshot |
| Any | 10 | The server could not start or connect |
| Any | 60 | The result is indeterminate, for example a timeout |

Exit 60 is not a pass. Treat it as a failure and look at the log; it usually
means the server hung or the `--timeout` was too short for a cold runner.

## Stricter or looser

- `--fail-on warning` makes SHOULD violations fail too.
- `--allow LSP-SEM-008` accepts one rule you have decided to live with. Prefer
  that over lowering `--fail-on`, so new rules still gate.
- `--client vscode --client neovim --spec all` runs the check for each editor
  and both LSP versions in one step.

## Several operating systems

Language servers often break on Windows paths and line endings first. Add a
matrix:

```yaml
    strategy:
      fail-fast: false
      matrix:
        os: [ubuntu-latest, macos-latest, windows-latest]
    runs-on: ${{ matrix.os }}
    defaults:
      run:
        shell: bash
```

Build the server with `-o bin/my-server${{ runner.os == 'Windows' && '.exe' || '' }}`
on Windows, or reference it through an [`lspdev.toml`](../reference/config.md)
profile so the path lives in one place.

## Performance budgets

`lspdev bench` exits 50 when a budget is exceeded or a run regresses against
its baseline. Shared runners are noisy, so keep budgets loose in CI and tight
on a dedicated machine. See [Benchmark a language server](bench.md).
