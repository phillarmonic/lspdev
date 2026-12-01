---
description: "Start a language server, run the initialize handshake, and print the capabilities it advertises."
---

# Inspect a language server

Before you test a server, it helps to see what it claims to do. `lspdev
inspect` runs the handshake an editor runs, prints what the server
answered, and shuts it down cleanly.

```bash
lspdev inspect -- gopls serve
```

Everything after `--` is the server's argv. lspdev runs it directly,
without a shell, and talks to it over stdio.

## What happens

```mermaid
sequenceDiagram
  participant L as lspdev
  participant S as server
  L->>S: initialize (client capabilities of the chosen profile)
  S-->>L: InitializeResult
  L->>S: initialized
  S-)L: registerCapability, configuration, logMessage, progress...
  Note over L,S: lspdev waits until the server is quiet for 200ms
  L->>S: shutdown
  S-->>L: null
  L->>S: exit
  Note over S: process exits, lspdev records the code
```

lspdev answers the server's own requests while it waits, as an editor
would: it accepts registrations, returns your settings for
`workspace/configuration`, and creates progress tokens. The report shows
what the server did with that window.

## Reading the report

```text
Server:     lablsp 0.1.0
Client:     vscode, LSP 3.17
Encoding:   utf-16
Timing:     connect 2.2ms, initialize 289.3ms, shutdown 200µs, exit 1.4ms
Exit code:  0
```

- **Encoding** is the position encoding the two sides agreed on. A server
  that does not answer `positionEncoding` gets UTF-16, as the
  specification says.
- **Timing** shows where a slow start goes. A long `initialize` usually
  means the server indexes before it answers.
- **Exit code** should be 0 after `shutdown`. Anything else fails the
  command with class 20.

Below that come the capabilities exactly as sent, then any dynamic
registrations and messages.

## Try different clients

Servers often advertise less to a client that supports less. Compare what
a server offers to Neovim and to a minimal client:

```bash
lspdev inspect --client neovim -- rust-analyzer
lspdev inspect --client minimal -- rust-analyzer
```

The [client profiles guide](client-profiles.md) lists what each profile
declares.

## Keep the command in a profile

Put the argv, environment, and settings in `lspdev.toml` and drop the
`--`:

```toml
[profiles.gopls]
command = ["gopls", "serve"]
settings = '{"gopls":{"staticcheck":true}}'
```

```bash
lspdev inspect --profile gopls
```

The [configuration reference](../reference/config.md) lists every key.

## When it fails

| Exit | Message starts with | Usually means |
| --- | --- | --- |
| 10 | `process start:` | The binary is not on `PATH` or not executable |
| 10 | `initialize: the server closed the connection` | The server crashed during the handshake. The message ends with its stderr |
| 20 | `initialize: decode initialize result` | The server sent a result that is not an `InitializeResult`, such as a string where an object belongs |
| 60 | `initialize: timed out` | The server never answered `initialize`. Raise `--timeout` for slow starters |

Add `--format json` for the same report as one line of JSON, which is what
scripts and agents should read. The [`inspect` reference](../reference/cli/inspect.md)
documents every field.
