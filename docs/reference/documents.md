---
description: "How lspdev counts LSP positions in UTF-16, UTF-8, and UTF-32, applies content changes, and applies TextEdits and WorkspaceEdits, including the overlap, version, and file operation rules it enforces."
---

# Positions, edits, and workspace edits

Every column lspdev sends, receives, or compares goes through one document
model. This page states the rules it follows. Scenarios, autofix checks, and
conformance rules all rely on them.

## Position encodings

An LSP `Position` is a zero-based line and character. What a character counts
depends on the `positionEncoding` the client and server negotiate:

| Encoding | One character is | `a😀b`, column of `b` |
| --- | --- | --- |
| `utf-16` (default) | one UTF-16 code unit | 3 |
| `utf-8` | one byte | 5 |
| `utf-32` | one Unicode code point | 2 |

If the server does not announce a `positionEncoding`, lspdev uses `utf-16`,
as the specification requires. `positionEncoding` exists from LSP 3.17 on, in
both versions lspdev supports.

Lines end at `\n`, `\r\n`, or `\r`. A document that ends with a line break
has an empty last line after it.

### Positions lspdev rejects

| Problem | Example | What lspdev does |
| --- | --- | --- |
| Character inside a code point | UTF-16 column 2 in `a😀b`, between the two surrogates | error `inside-code-point` |
| Line past the last line | line 4 of a 4-line document | error `line-out-of-range` |
| Character past the end of its line | column 99 of `ab` | clamps to the line end, as the specification says; strict checks report `character-out-of-range` |
| Range end before its start | `2:0-1:0` | error `inverted-range` |

A position can never sit between the `\r` and `\n` of a CRLF.

## Content changes

`textDocument/didChange` changes apply in array order, each against the
result of the one before it. A change without a range replaces the whole
document. The new version must be greater than the current one. When any
change fails, the document keeps its old content and version.

## Text edit lists

A list of `TextEdit`s, such as a formatting result or one
`TextDocumentEdit`, follows the specification's rules:

- Every range refers to the document before any edit in the list, so the
  array order does not change the result.
- Ranges must not overlap. Touching is fine: `0:0-0:5` and `0:5-0:6` apply
  together, while `0:2-0:6` and `0:4-0:8` fail with an overlap error naming
  both edits.
- Several inserts at one position appear in array order.
- An insert at the position where a replacement starts goes before the
  replacement text.

Nothing is applied when any edit in the list is invalid.

## Workspace edits

lspdev applies a `WorkspaceEdit` to an in-memory workspace the way a client
does:

- When `documentChanges` is present, its operations run in order and
  `changes` is ignored. Otherwise each document in `changes` is edited, in
  URI order.
- A `TextDocumentEdit` with a version only applies to an open document at
  exactly that version. Anything else is a stale version error. A `null`
  version skips the check.
- `create` fails on an existing file unless `overwrite` (replace it with an
  empty file) or `ignoreIfExists` (skip) is set; `overwrite` wins when both
  are.
- `rename` moves a file or every file under a folder. An existing target
  fails unless `overwrite` or `ignoreIfExists` is set.
- `delete` removes a file, or a folder when `recursive` is set. A missing
  target fails unless `ignoreIfNotExists` is set.
- Every `annotationId` must name an entry of `changeAnnotations`. The result
  lists the annotations used and whether any of them asks for confirmation.
- Snippet text edits (LSP 3.18) are reported as unsupported for now rather
  than applied with their placeholders.

A workspace edit applies completely or not at all. If the fourth operation
fails, the first three are undone, and the error names the failing
operation's index in `documentChanges`. Open documents that were edited move
to their next version once the whole edit has applied.

Overlapping edits and stale versions are the server's fault under the
specification, so conformance checks report them as violations.
