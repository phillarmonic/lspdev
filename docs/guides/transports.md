---
description: "Launch a server on stdio, connect to one over TCP, or let lspdev listen and pass the port to the server. Covers shutdown, stderr capture, timeouts, and exit classes."
---

# Connect over stdio or TCP

lspdev speaks the LSP base protocol over a byte stream, and it can get
that stream three ways:

| Mode | How it connects | Who runs the server |
| --- | --- | --- |
| stdio | Launches the server and uses its stdin and stdout | lspdev |
| TCP connect | `--tcp host:port` dials a listening server | You, or lspdev when you also give a command |
| TCP listen | `--listen` listens on a free port and puts it into the server command as `{port}` | lspdev |

The mode doesn't change any results. Every check, scenario, and recording
runs over the same JSON-RPC connection on top of whichever stream you pick.
The project's transport tests hold all three modes to one echo conformance
check: concurrent requests have to come back byte for byte, a
server-initiated notification has to arrive, and closing must leave
nothing running.

## stdio

stdio is the default. Everything after `--` is the server command, run
directly with no shell in between, so quoting is exactly what you typed.

```bash
lspdev inspect -- xdrun cmd:lsp
lspdev inspect -- pog --lsp
```

A bare command name is looked up on `PATH`. A path with spaces works
as-is, because argv never passes through a shell.

## TCP connect

Use `--tcp` when a server is already listening, for example one running
under a debugger or inside a container:

```bash
lspdev inspect --tcp 127.0.0.1:7658
```

If you also give a command, lspdev starts it first and then dials until the
server accepts:

```bash
lspdev inspect --tcp 127.0.0.1:7658 -- my-server --port 7658
```

A server that is still starting refuses the first few dials, so a refused
dial is retried every 50 ms until the connect timeout (10 s by default)
runs out. A server that lspdev launched and that exits before accepting
fails right away, without waiting out the timeout.

## TCP listen

Some servers connect out to their client instead of listening. Use
`--listen`, and put `{port}` wherever the server expects the port:

```bash
lspdev inspect --listen -- my-server --client-port {port}
lspdev inspect --listen -- my-server --connect=127.0.0.1:{port}
```

lspdev listens on `127.0.0.1` on a port the OS picks, replaces every
`{port}` in the command, starts the server, and waits for it to connect.
The first connection is the session, and the listener closes after it. A
command without `{port}` is rejected with exit 2, because the server would
have no way to learn where to connect.

## What lspdev does with the server process

When lspdev launches a server, in any mode:

- It sets the working directory and adds or overrides environment
  variables on top of the inherited environment.
- It keeps the last 64 KiB of the server's stderr. When the server fails,
  the error ends with that tail, which is usually where the panic or usage
  message is.
- On stdio it reads stdout until EOF, so a response the server writes just
  before it exits is never lost. In the TCP modes the stream is the
  socket, and stdout is drained and ignored so a chatty server can't block
  on a full pipe.
- It runs the server in its own process tree: a process group on Unix, a
  kill-on-close job object on Windows. When the server exits or is shut
  down, everything it started dies with it.

Shutdown escalates one step at a time:

```mermaid
flowchart LR
    A[Close stdin] -->|exits within grace| D[Done]
    A -->|still running after 2 s| B[SIGTERM to the group]
    B -->|exits within grace| D
    B -->|still running after 2 s| C[SIGKILL to the group]
    C --> D
```

Windows has no interrupt for a detached process, so there the escalation
goes straight from closing stdin to terminating the job. If you cancel a
run (Ctrl-C, or a cancelled context in `lspdevtest`), lspdev skips the
grace periods and kills the whole tree at once. No server process outlives
a cancelled run.

## Failures and exit classes

| What happened | Exit | What the message carries |
| --- | --- | --- |
| Empty command, command not on `PATH`, `--tcp` without a port, `--listen` without `{port}` | 2 | The bad value |
| Server exited before or during the session | 10 | Exit status and the stderr tail |
| No TCP connection before the timeout | 10 | Address, timeout, and the last dial error |
| `--listen`: the server never connected back | 10 | Listen address, timeout, and the stderr tail |
| Shutdown cut short by cancellation | 10 | The cancellation and the stderr tail |

A clean exit is not the same as correct behaviour. Whether the server
waited for `exit`, and whether it used exit code 0 after `shutdown` and 1
without it, are conformance rules in the lifecycle checks. The transport
layer only reports what the process did.

## Spec notes

LSP 3.17 and 3.18 both describe stdio, sockets, pipes, and node-ipc as
transports, and both use the same Content-Length framing on every one of
them. lspdev implements stdio and sockets. Named pipes and node-ipc are out
of scope. Inside `lspdevtest`, an in-memory pipe connects to a server
running in the same Go process, so a test needs no child process at all.
