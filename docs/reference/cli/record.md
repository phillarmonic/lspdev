---
description: "Convert a recording into a scenario suite with workspace fixtures and equals assertions on every recorded answer, ready for lspdev test."
---

# lspdev record

```text
lspdev record convert [flags] RECORDING [-- server argv...]
```

`record convert` turns a [recording](../recording-format.md) into a
[scenario suite](../scenario-format.md). It writes `suite.yaml` and a
`workspace/` directory into `--out`. Each document the editor opened
becomes a fixture, each message the editor sent becomes a step, and
each answer becomes that step's assertion. The
[recordings guide](../../guides/recordings.md) explains what the suite
holds and what it leaves out.

```bash
lspdev record convert --out tests/lsp/session session.jsonl -- ./bin/my-server --stdio
lspdev record convert --out tests/lsp/session --profile gopls session.jsonl
lspdev test tests/lsp/session/suite.yaml
```

The suite's target is the server command after `--`, `--profile`, or
`--tcp`. With none of these, it is the command the recording's header
names, which `lspdev proxy` fills in from its own arguments.

`record convert` never replaces a suite: when `--out` already holds a
`suite.yaml`, it stops with exit class 2.

## Flags

`--out DIR`
:   Where to write the suite and its workspace. Required.

`--name NAME`
:   The suite's name. Default: `recording` and the recording's run id.

`--profile NAME`, `--tcp HOST:PORT`
:   Target the suite at a profile from `lspdev.toml`, or at a server
    already listening. Give one of these or a command after `--`.

`--spec VERSION`
:   The LSP version the suite runs as. Default: the recording's, then
    `3.17`.

`--client PROFILE`
:   The client profile the suite runs as. Default: the recording's, then
    `vscode`. The runner sends this profile's capabilities, not the
    recorded ones, so pick the one closest to the editor you recorded.

## Output

Text mode names the suite, counts its steps and fixtures, and lists the
messages that got no step and why:

```text
wrote tests/lsp/session/suite.yaml: 13 steps, 1 fixtures
no step for 4 messages:
  message 1 (initialize): the runner sends it
  ...
```

With `--format json`, the result is
`{"suite": PATH, "fixtures": [...], "skipped": [...], "steps": N}`.

## Exit classes

| Code | When |
| --- | --- |
| 0 | The suite was written |
| 2 | Bad flags, a file that is not a recording, a recording with nothing to convert or no server to target, or an existing suite in `--out` |
| 70 | The suite or a fixture could not be written |
