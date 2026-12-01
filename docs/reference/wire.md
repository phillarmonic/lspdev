---
description: "How lspdev reads and writes the LSP base protocol: Content-Length framing, the framing anomalies it records with byte offsets, request correlation, cancellation, and timeouts."
---

# Wire protocol

Every lspdev connection speaks the LSP base protocol: a header block, a blank
line, and a JSON-RPC 2.0 body of exactly `Content-Length` bytes.

```text
Content-Length: 52\r\n
Content-Type: application/vscode-jsonrpc; charset=utf-8\r\n
\r\n
{"jsonrpc":"2.0","method":"initialized","params":{}}
```

lspdev always writes this exact form: a `Content-Length` header, `\r\n` line
endings, no `Content-Type`, and a deterministic JSON body. When it reads, it
is strict but it does not hide anything. A lenient editor quietly accepts an
LF-only separator or a wrong length; lspdev reads past what it safely can and
records each departure as an anomaly, with the byte offset from the start of
the stream where it happened. Conformance rules cite these anomalies, so a
report can say "byte 1873: header line ends in LF, not CRLF".

## Framing anomalies

| Kind | Meaning | Reading continues |
| --- | --- | --- |
| `lf-separator` | A header line ends in `\n` instead of `\r\n`. | yes |
| `stray-bytes` | Bytes before the first header, such as a blank line or log output on stdout. | yes |
| `malformed-header` | A header line without the `name: value` form. | yes |
| `missing-header-space` | A header with no space after the colon. | yes |
| `header-case` | `content-length` or another known header spelled with different case. | yes |
| `unknown-header` | A header other than `Content-Length` and `Content-Type`. | yes |
| `duplicate-header` | The same header twice in one frame. | yes |
| `legacy-charset` | `charset=utf8`, which the specification accepts only for backwards compatibility. | yes |
| `unsupported-charset` | Any charset other than `utf-8`. | yes |
| `invalid-utf8` | The body is not valid UTF-8. | yes |
| `invalid-json` | The body is not JSON. | yes |
| `content-length-short` | The JSON value continues past the body: `Content-Length` is too small. | yes, but the next frame usually starts mid-message |
| `content-length-long` | The body holds bytes after the JSON value: `Content-Length` is too large. | yes |
| `missing-content-length` | A header block without `Content-Length`. | no |
| `invalid-content-length` | A `Content-Length` that is not a non-negative decimal integer. | no |
| `excessive-content-length` | A `Content-Length` above the limit (64 MiB by default). | no |
| `truncated-header` | The stream ended inside a header block. | no |
| `truncated-body` | The stream ended before `Content-Length` bytes arrived. | no |

The offset points at the byte that is wrong: the `\n` of an LF-only line, the
first byte of a bad header line, the first invalid UTF-8 byte, or the first
byte after the JSON value for `content-length-long`. Offsets count from the
start of the connection, not the frame, so they line up with a recording.

When a frame cannot be delimited (the last five rows), the connection ends.
There is no safe way to find the next message without a length.

## Requests, responses, and cancellation

Requests lspdev sends get numeric ids starting at 1. A response is matched to
its request by id, so responses may arrive in any order.

```mermaid
sequenceDiagram
  participant L as lspdev
  participant S as server
  L->>S: request id 7 (textDocument/hover)
  Note over L: request timeout or caller cancels
  L->>S: $/cancelRequest {"id": 7}
  Note over L: the call returns a timeout or cancellation error at once
  S-->>L: response id 7, if any, is ignored
```

- A call ends when its response arrives, when its deadline passes, or when
  the caller cancels it. On a deadline or cancellation lspdev sends
  `$/cancelRequest` with the id and stops waiting. A response that arrives
  later is dropped.
- Requests the server sends to lspdev, such as `workspace/configuration`, run
  concurrently. A `$/cancelRequest` from the server cancels the matching
  handler. A request lspdev has no handler for gets a `-32601` (method not
  found) error response.
- Closing the connection fails every pending request at once with a
  "connection closed" error and waits for the read loop and request handlers
  to return, so a closed connection leaves no goroutines behind.

## Observing traffic

Every frame in either direction, including frames that did not decode, goes
to an optional tap as an event with:

- the direction, inbound or outbound
- a sequence number starting at 1
- monotonic time since the connection opened
- the raw frame bytes, headers included
- the decoded message, if the body was a JSON-RPC message
- the framing anomalies found in the frame

An outbound frame reaches the tap before it is written, and an inbound
frame reaches it before its handler runs. So the tap always sees a request
before the response to it, however fast the peer answers, and sequence
numbers follow that order. A frame that fails to write still reaches the
tap. The recorder, the proxy, and the conformance engine all build on this
tap.
