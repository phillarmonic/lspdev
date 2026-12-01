---
description: "Diagnose spawn failures, connection timeouts, framing errors, and indeterminate results."
---

# Troubleshoot lspdev runs

Every lspdev command exits with a stable class, so a script can branch on the code and a person can start from the right place. This page lists what usually causes each class, then the platform details that most often explain a run that passes on one machine and fails on another.

## Exit classes

| Code | Class | Usual cause | Look at first |
| --- | --- | --- | --- |
| 0 | ok | Nothing went wrong. | |
| 2 | usage | A bad flag, a missing argument, or a config file that does not parse. | The message on stderr names the flag or file. |
| 10 | connection | The server could not be spawned, or it could not be reached. | The server command, its `PATH`, and its stderr. |
| 20 | protocol | A framing error, an invalid JSON-RPC message, or an error-level conformance violation. | The rule id in the report, then a recording of the exchange. |
| 30 | assertion | A scenario expectation or fuzz invariant failed. | The expected and actual values in the report. |
| 40 | interface change | `diff` found a change in the server's public interface. | The diff output. |
| 50 | budget | A performance budget was exceeded, or a run regressed against its baseline. | The bench report and its baseline. |
| 60 | incomplete | The result is indeterminate, for example a request that timed out. | Timeouts and whether the server finished indexing. |
| 70 | internal | A bug in lspdev itself. | Report it with the command and its output. |

## Stopping the server

lspdev shuts a server down in phases. Each phase waits a grace period (two seconds by default) for the server to exit on its own: lspdev closes stdin, then interrupts, then kills.

- On Linux and macOS the server runs in its own process group. The interrupt is `SIGTERM` to the group and the kill is `SIGKILL` to the group, so helper processes the server started go with it.
- On Windows a console child has no graceful interrupt, so lspdev skips that phase. The server runs inside a job object created with kill-on-close, and the kill phase terminates the whole job, helpers included. If lspdev itself dies, closing the job handle still takes the server down.
- Ctrl-C cancels the run and starts the same shutdown sequence.

If a server leaves processes behind on Linux or macOS, it probably moved them into a new session or process group, which takes them out of lspdev's reach.

## File URIs across platforms

lspdev converts paths to `file://` URIs and back the same way on every system, and the test matrix runs those conversions on Linux, macOS, and Windows.

- **Drive letters.** `C:\src\main.go` becomes `file:///C:/src/main.go`. Servers differ in how they send drive letters back: `file:///c:/…` and `file:///c%3A/…` are both common. lspdev compares the drive letter case-insensitively and decodes `%3A`, so a location assertion matches whichever form the server uses. The rest of the path is compared exactly.
- **UNC shares.** `\\server\share\x.go` becomes `file://server/share/x.go`, with the server name in the URI host. On Linux and macOS a `file://` URI that names a remote host is rejected, because there is no way to open it. `file://localhost/…` is treated as a local path everywhere.
- **Spaces and non-ASCII names.** Path segments are percent-encoded as UTF-8, so `my dir/café.go` becomes `my%20dir/caf%C3%A9.go`. A server that sends the decoded form still matches.
- **Case-insensitive file systems.** Only the drive letter is folded. If a server reports `Main.go` for a file opened as `main.go` on macOS or Windows, the assertion fails, and that is usually a server bug worth reporting.

## Line endings

LSP positions count UTF-16 code units within a line, and a `\r\n` pair ends one line, not two. lspdev's document model handles LF, CRLF, and a lone CR, so a scenario gives the same positions on every system as long as the file bytes are the same.

Git can change those bytes on checkout. This repository's `.gitattributes` keeps text files at LF and marks the CRLF fixtures `-text` so they are never converted. When a scenario in your own repository passes on Linux and fails on Windows at the end of a line, check whether `core.autocrlf` rewrote the fixture, and pin it with a `.gitattributes` entry.

## Running the platform tests

`xdrun matrix` runs the process, transport, URI, and CLI tests on the current system. CI runs it on Linux, macOS, and Windows before the full `xdrun ci` gate.
