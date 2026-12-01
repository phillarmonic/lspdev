---
description: "The JSONL file lspdev writes when it records an LSP session: the header, one entry per message, and redaction that removes source text while every position stays valid."
---

# Recording format

A recording is a JSON Lines file: one JSON object per line. The first
line is a header that says what the file is. Every line after it is one
message, in the order it crossed the wire, with the side that sent it
and when. Replay and record-to-scenario both read this format, and a
recording can be redacted so it holds no source text and can still be
shared.

```text
{"started":"2026-11-27T09:10:29.254814Z","format":"lspdev-recording","run_id":"01a21c45-3c86-7a83-bb38-fbcbde18af12","generator":"lspdev 0.1.0","spec":"3.17","client":"vscode","version":1}
{"from":"client","message":{"jsonrpc":"2.0","id":1,"method":"initialize","params":{…}},"seq":1,"elapsed_ns":412000}
{"from":"server","message":{"jsonrpc":"2.0","id":1,"result":{…}},"seq":2,"elapsed_ns":9310000}
```

lspdev writes every line deterministically: the fields always in the
same order, the message compacted with its members in the order they
were sent. Reading a recording and writing it again
gives the same bytes, so a recording checked into a repository only
changes in a diff when the session did.

## Header

| Field | Type | Meaning |
| --- | --- | --- |
| `format` | string | Always `lspdev-recording`. |
| `version` | integer | The format version, `1`. lspdev refuses a version it does not read. |
| `run_id` | string | A UUIDv7, so recordings sort by when they started. |
| `started` | string | When the session began, in UTC. Informational only: entries carry their own times. |
| `generator` | string | The lspdev that wrote the file. |
| `spec` | string | The LSP version, when the recorder knows it. |
| `client` | string | The client profile, when the recorder knows it. A proxy in front of a real editor knows neither. |
| `server` | array of strings | The server command, for a person reading the file. |
| `redacted` | boolean | `true` when the document text was masked. See [Redaction](#redaction). |

Fields with no value are left out.

## Entries

| Field | Type | Meaning |
| --- | --- | --- |
| `seq` | integer | Numbers messages from 1 in the order the connection saw them. |
| `elapsed_ns` | integer | Monotonic nanoseconds since the session started. Wall-clock changes never move it. |
| `from` | string | `client` or `server`: the side that sent the message. |
| `message` | object | The JSON-RPC body, compacted, member order as sent. |
| `raw` | string | The whole frame, headers included, exactly as it crossed the wire. |
| `anomalies` | array | [Framing anomalies](wire.md) in the frame, such as `lf-separator` or `stray-bytes`. |
| `redactions` | array | The strings redaction masked in this message. |

`message` is the normal case. `raw` is kept only when the message alone
cannot stand for the frame: when the frame had anomalies, so replay can
send the same broken bytes, or when its body was not valid JSON, in
which case `message` is left out. `raw` is a JSON string, so bytes that
are not valid UTF-8 come back as U+FFFD.

## Rebuilding documents

A reader can replay the client's `didOpen`, `didChange`, and `didClose`
notifications to know each document's text at every point in the
session. It counts positions in the encoding the server picked in its
`initialize` answer, UTF-16 when it picked none, exactly as the server
had to. A `didChange` that does not apply, because its range falls
outside the document or its version does not increase, means the
recording and the documents disagree, and reading stops there with the
entry's `seq`.

```mermaid
flowchart LR
  open["didOpen<br/>text, version"] --> doc["document"]
  change["didChange<br/>ranges in the<br/>negotiated encoding"] --> doc
  close["didClose"] --> gone["forgotten"]
  doc --> check["requests and answers<br/>point into it"]
```

## Redaction

A recording of real work holds real source code. Redaction masks the
text and keeps everything a test or a bug report needs: methods, URIs,
ranges, diagnostic codes, and the session's timing.

Redaction rewrites the string values of these members, wherever they
appear in a message: `text`, `newText`, `contents`, `value`, `label`,
`detail`, `documentation`, and `insertText`. Every other string stays.

Each masked character becomes a placeholder of the same width:

| Character | Bytes in UTF-8 | Units in UTF-16 | Placeholder |
| --- | --- | --- | --- |
| ASCII, such as `a` | 1 | 1 | `x` |
| Latin-1 and similar, such as `é` | 2 | 1 | `ß` |
| The rest of the BMP, such as `€` | 3 | 1 | `•` |
| Beyond the BMP, such as `𝄞` | 4 | 2 | `𝑥` |

Line breaks, spaces, and tabs are kept. Every line therefore keeps its
length in UTF-8, UTF-16, and UTF-32, and every position and range in
the recording still lands at the same place in the rebuilt documents,
whichever encoding the server negotiated. lspdev's own tests record a
session over text with `é`, `𝄞`, and `✓` in it, redact it, and check
every position in it against the rebuilt documents.

Each masked string is listed in the entry's `redactions`, with a JSON
pointer to where it was and the SHA-256 of the original:

```json
{"path": "/params/textDocument/text", "sha256": "4f1c…"}
```

Two equal texts keep equal hashes, so you can still tell that the text
a server answered with is the text a client sent. When the entry kept
its `raw` frame, the frame is rebuilt around the redacted body with its
`Content-Length` corrected, and its other header bytes, anomalies
included, stay as they were. The header's `redacted` becomes `true`.

## Compatibility

lspdev rejects members it does not know, in the header and in every
entry, so it never silently drops something a newer format added. Any
new field comes with a new version, and an lspdev that does not read
that version refuses the file and says which version it reads.
