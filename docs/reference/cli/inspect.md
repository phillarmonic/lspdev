---
description: "Print the capabilities a language server advertises."
---

# lspdev inspect

```text
lspdev inspect [flags] [-- server argv...]
```

`inspect` starts the server, runs `initialize` and `initialized`, waits for
the server to go quiet, and then shuts it down with `shutdown` and `exit`.
It prints what the server told the client along the way:

- the server name and version from `serverInfo`
- the negotiated position encoding
- the `capabilities` object, exactly as the server sent it
- the dynamic registrations it made with `client/registerCapability`
- the `window/showMessage`, `window/logMessage`, telemetry, and trace
  messages it sent
- how long connect, initialize, shutdown, and exit took
- the exit code the server process ended with

```bash
lspdev inspect -- gopls serve
lspdev inspect --client neovim --spec 3.18 -- rust-analyzer
lspdev inspect --profile gopls          # from lspdev.toml
lspdev --format json inspect -- ./bin/my-server --stdio
```

```text
Server:     lablsp 0.1.0
Client:     vscode, LSP 3.17
Encoding:   utf-16
Timing:     connect 2.2ms, initialize 289.3ms, shutdown 200µs, exit 1.4ms
Exit code:  0

Capabilities:
  {
    "positionEncoding": "utf-16",
    "hoverProvider": true,
    ...
  }

Registrations:
  lab-watch  workspace/didChangeWatchedFiles  {"watchers":[{"globPattern":"**/*.lab"}]}
```

## Flags

`--quiet DURATION`
:   After `initialized`, wait until the server has sent nothing for this
    long before shutting it down, so late registrations and log messages
    make it into the report. Default `200ms`.

The [server flags](index.md#server-flags) choose the server and the client
lspdev plays.

## JSON

```json
{"ok":true,"command":"inspect","result":{"serverInfo":{"name":"lablsp","version":"0.1.0"},"capabilities":{"positionEncoding":"utf-8","hoverProvider":true},"spec":"3.17","clientProfile":"neovim","positionEncoding":"utf-8","registrations":[{"id":"lab-watch","method":"workspace/didChangeWatchedFiles","registerOptions":{"watchers":[{"globPattern":"**/*.lab"}]}}],"messages":[],"timing":{"connectMs":1.352,"initializeMs":6.179,"shutdownMs":0.415,"exitMs":1.393},"exit":{"code":0,"known":true,"forced":false}}}
```

`capabilities` is the server's object byte for byte, not lspdev's decoding
of it, so a member lspdev does not know about still shows up. Timings are
milliseconds. In `exit`, `known` is false when lspdev dialed a server it
did not launch, and `forced` is true when the server ignored `exit` and was
killed.

## Exit classes

| Code | When |
| --- | --- |
| 0 | The server initialized and shut down cleanly with exit code 0 |
| 2 | Bad flags, an unknown `--client` or `--spec`, or a bad `lspdev.toml` |
| 10 | The server could not be started, the connection failed, or it closed the stream during the handshake. The message carries the tail of its stderr |
| 20 | The `initialize` result does not decode as an `InitializeResult`, the server answered with an error, or it exited with a non-zero code after `shutdown` |
| 60 | The command timed out before the server finished |

A non-zero exit after a clean `shutdown` still prints the report in human
mode, then exits 20.
