---
description: "The lspdev configuration file: server commands, profiles, budgets, and defaults."
---

# Configuration

`lspdev.toml` names the servers you test, so a command can say
`--profile gopls` instead of repeating the server's argv, environment, and
settings each time.

```toml
version = 1
default_profile = "gopls"

[profiles.gopls]
command = ["gopls", "serve"]      # argv, never run through a shell
cwd = "."
root = "testdata/project"
client_profile = "neovim"
spec = "3.18"
timeout = "45s"
settings = '{"gopls":{"staticcheck":true}}'

[profiles.gopls.env]
GOFLAGS = "-mod=mod"

[profiles.remote]
transport = "tcp"
address = "127.0.0.1:9257"
```

## Finding the file

When a server command gets no argv after `--`, lspdev looks for
`lspdev.toml`, then `.lspdev.toml`, in the current directory and each
parent in turn, and uses the first it finds. `--config PATH` names the
file instead.

`--profile NAME` picks a profile. Without it, lspdev uses
`default_profile`, or the only profile when there is just one. Flags given
on the command line, such as `--client` or `--tcp`, override the profile.
Giving both an argv after `--` and `--profile` is a usage error.

## Top-level keys

| Key | Type | Meaning |
| --- | --- | --- |
| `version` | integer | The file format. Only `1` exists. Optional |
| `default_profile` | string | The profile used when no `--profile` is given |

## Profile keys

Each profile is a `[profiles.NAME]` table.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `command` | string array | | The server argv. Required for `stdio` and `listen` |
| `cwd` | string | the file's directory | The server's working directory |
| `transport` | string | `stdio` | `stdio`, `tcp` to dial `address`, or `listen` to let the server connect to the port lspdev substitutes for `{port}` in `command` |
| `address` | string | | `host:port` for `tcp` |
| `spec` | string | `3.17` | The LSP version to check against: `3.17` or `3.18` |
| `client_profile` | string | `vscode` | The [client profile](../guides/client-profiles.md) lspdev plays |
| `root` | string | | The workspace root sent in `initialize` |
| `timeout` | duration | `30s` | Bounds a whole command, such as `45s` or `2m` |
| `settings` | JSON string | | What lspdev answers `workspace/configuration` with |
| `settings_file` | string | | A JSON file holding the same |
| `init_options` | JSON string | | `initializationOptions` sent in `initialize` |
| `init_options_file` | string | | A JSON file holding the same |

A `[profiles.NAME.env]` table adds environment variables on top of
lspdev's own environment.

A `[profiles.NAME.budgets]` table holds the limits
[`lspdev bench`](cli/bench.md#budgets) checks when it runs against the
profile. Quote a key that names a method, since it has a slash:

```toml
[profiles.gopls.budgets]
startup = "2s"
"textDocument/hover" = "150ms"
"textDocument/completion:p99" = "400ms"
peak_rss = "1GiB"
```

Relative paths in `cwd`, `root`, `settings_file`, and `init_options_file`
resolve against the directory that holds the configuration file, not the
directory lspdev runs in. `settings` and `settings_file` cannot both be
set, and neither can `init_options` and `init_options_file`. Use a
literal string (single quotes) for inline JSON, so its double quotes need
no escaping.

## Syntax

The file is a small subset of TOML: tables `[profiles.NAME]`,
`[profiles.NAME.env]`, and `[profiles.NAME.budgets]`, keys with basic (`"..."`) or literal (`'...'`)
strings, integers, booleans, one-line arrays of strings, and `#`
comments. Anything else, including an unknown key or table, is an error
that names the file and line:

```text
lspdev: config lspdev.toml:7: unknown profile key "flavour"
```

A bad configuration file exits with class 2 (`usage`).
