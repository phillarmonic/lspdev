---
description: "The lspdev command line, its global flags, output conventions, and the exit classes every command returns."
---

# CLI reference

```text
lspdev [--format human|json] <command> [args]
```

One command makes one connection to one server. Results go to stdout,
diagnostics and logs go to stderr, and the outcome is an exit class. The
output conventions match [mcpdev](https://github.com/phillarmonic/mcpdev).

## Global flags

`--format human|json`, `-o`
:   `human` (the default) prints readable text. `json` prints one
    deterministic JSON envelope per command.

`--help`, `-h`
:   Print usage and the list of commands.

## Output

In human mode a successful command prints its result on stdout. A failing
command prints one `lspdev: <message>` line on stderr and nothing on stdout.

In JSON mode every command prints exactly one line on stdout. A success looks
like this:

```json
{"ok":true,"command":"version","result":{"version":"0.1.0","commit":"eae633ce2a90...","build_time":"2026-11-26T11:57:35Z","build_time_policy":"vcs_time","goos":"darwin","goarch":"arm64","snapshot_schema":1}}
```

A failure keeps the same `ok`, `command`, and `error` fields as mcpdev and
adds the exit class by name and number:

```json
{"ok":false,"command":"nope","error":"unknown command nope","class":"usage","exit_code":2}
```

Commands with a richer result, such as a test report, print their own
envelope with `"ok":false` instead. The stderr line is written either way.
JSON output is deterministic: the same input gives the same bytes, with object
keys in a fixed order.

## Commands

| Command | Purpose |
| --- | --- |
| [`version`](version.md) | Print the lspdev build identity |
| [`inspect`](inspect.md) | Print the capabilities a server advertises |
| [`request`](request.md) | Send one LSP request and print the result |
| [`hover`](hover.md) | Print the hover at a position |
| [`diagnostics`](diagnostics.md) | Open files and print the diagnostics the server reports |
| [`actions`](actions.md) | List code actions at a range, and apply one |
| [`check`](check.md) | Run the zero-authoring conformance probe battery |
| [`test`](test.md) | Run declarative scenario files |
| [`snapshot`](snapshot.md) | Snapshot a server's advertised interface |
| [`diff`](diff.md) | Compare two snapshots |
| [`watch`](watch.md) | Rebuild and recheck on every change |
| [`proxy`](proxy.md) | Validate traffic between an editor and a server |
| [`replay`](replay.md) | Replay a recording against a server |
| [`record`](record.md) | Convert a recording into a scenario suite |
| [`fuzz`](fuzz.md) | Fuzz and stress a server |
| [`bench`](bench.md) | Measure startup, latency, and memory against budgets and a baseline |
| [`rules`](rules.md) | List conformance rules |
| [`coverage`](coverage.md) | Report spec requirement coverage |

## Server flags

Every command that talks to a server takes the server's argv after `--`,
or reads a profile from [`lspdev.toml`](../config.md) when nothing follows
`--`. These flags choose the server and how lspdev talks to it, and they
override the profile:

`--config PATH`
:   Read profiles from this file instead of the nearest `lspdev.toml`.

`--profile NAME`
:   The profile to use. Defaults to `default_profile`, or the only one.

`--spec 3.17|3.18`
:   The LSP version to drive and check against. Default `3.17`.

`--client NAME`
:   The [client profile](../../guides/client-profiles.md) lspdev plays:
    `minimal`, `maximal`, `vscode` (the default), `neovim`, `zed`, `lsp4ij`,
    or `helix`.

`--root DIR`
:   The workspace root sent in `initialize`.

`--tcp HOST:PORT`
:   Connect to a server that is already listening, instead of stdio.

`--listen`
:   Listen on a free port and start the server with `{port}` in its argv
    replaced by that port, for servers that connect back.

`--settings JSON`
:   What lspdev answers `workspace/configuration` with.

`--timeout DURATION`
:   Bound the whole command, handshake and shutdown included. Default
    `30s`. Running out exits 60.

Flags and positional arguments can come in any order before `--`.

## Exit classes

Every command returns one of these codes. Scripts and CI should branch on the
class, not on output text.

| Code | `class` | Meaning |
| --- | --- | --- |
| 0 | `ok` | The command finished and found nothing to report |
| 2 | `usage` | Bad arguments, flags, or configuration |
| 10 | `connection` | The server could not be spawned, the TCP connection failed, or connecting timed out |
| 20 | `protocol` | The server broke the base protocol, or a conformance check found an error-level violation |
| 30 | `assertion` | A scenario expectation or a fuzz invariant failed |
| 40 | `interface_change` | `diff` found a change in the server's public interface |
| 50 | `budget` | A latency budget was exceeded or a run regressed against its baseline |
| 60 | `incomplete` | The result is indeterminate, for example a run that stopped before it could decide |
| 70 | `internal` | A bug in lspdev itself |

Codes 0 to 40, 60, and 70 mean the same thing in mcpdev. Code 50 is specific
to lspdev.

