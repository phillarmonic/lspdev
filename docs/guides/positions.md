---
description: "Address positions with inline markers, explicit line and character pairs, or text anchors, all UTF-16 aware."
---

# Mark positions in test documents

A test that asks a server for hover, completion, or a rename has to say
where. lspdev accepts three ways to name a place in a document, and all of
them resolve through the same document model, so a column is always counted
in the position encoding the server negotiated. That is UTF-16 code units
unless the server picked something else.

| Form | Looks like | Best for |
| --- | --- | --- |
| Inline marker | `fn {|cursor}main()` | Most tests: the place is visible in the source |
| Text anchor | `{find: "main", occurrence: 1, offset: 2}` | Documents you cannot annotate, such as files on disk |
| Explicit position | `{line: 3, character: 7, encoding: utf-16}` | Reproducing a position copied from a log or an editor |

## Inline markers

Write markers straight into the document text. lspdev strips them before it
sends the document, and the clean text is byte for byte the original with the
markers removed.

- `{|name}` marks a position.
- `{[name}` starts a range and `{name]}` ends it.

```text
fn {[sig}greet(name: str) -> str{sig]} {
    let msg = "héllo, " + {|arg}name;
    {[ret}return msg{ret]};
}
```

Here `arg` is line 1, character 26 in UTF-16. The `é` is one UTF-16 unit
but two UTF-8 bytes, so the same marker is character 27 for a server that
negotiated `utf-8`.

Ranges can nest and can overlap, because each end pairs with its start by
name:

```text
{[outer}a{[inner}b{[cross}c{inner]}d{outer]}e{cross]}
```

A position name used where a range is expected gives an empty range at that
position. A range name used where a position is expected gives the range
start.

### Text that only looks like a marker

Braces in ordinary code stay as they are. `{`, `{}`, `{name}`, and
`{ [x}` are not markers, because a marker needs `|` or `[` right after the
opening, or a name followed by `]` and the closing.

To write marker syntax literally, double the opening delimiter:
`{{|braces}` stays in the clean text as `{|braces}`.

### Other delimiters

When the language under test uses `{|` or `{[` itself, pick other
delimiters for the suite. drun specs interpolate with `{$name}`, so a drun
suite might use `<<` and `>>`:

```text
task "<<[build>>build<<build]>>" means "Build the binary":
  run "go build -o {$out} ./cmd/<<|cmd>>{$name}"
```

### Marker errors

A broken marker is a mistake in the test, not in the server, so it stops the
run with exit class 2 (usage). The message names the file, the line and
column of the marker in the annotated source, and the marker itself:

```text
hover.lsp:2:3: malformed marker {|} c
```

| Problem | Example |
| --- | --- |
| `malformed marker` | `{|}` with no name, or `{[r` with no closing delimiter |
| `duplicate marker name` | two markers named `a`, including one position and one range |
| `unclosed range` | `{[open}` with no `{open]}` |
| `range end without a start` | `{gone]}` with no `{[gone}` |
| `marker splits a CRLF line break` | a marker between `\r` and `\n` |
| `marker splits a code point` | a marker whose surrounding bytes join into one character once it is stripped, which only happens with invalid UTF-8 |

The column in these messages counts Unicode code points in the annotated
source, the way an editor's status bar does, not UTF-16 units.

## Text anchors

An anchor finds a place by searching the clean text.

```yaml
find: "🎉"
occurrence: 2   # the second match; 1 when omitted
offset: 1       # move right one code point from the start of the match
```

`offset` counts code points, so `offset: 1` steps over the whole emoji. It
can be negative to move left, and it can equal the length of `find` to point
just past the match. An anchor that is empty, not found often enough, or
moved past either end of the document fails with exit class 2 and says how
many matches the text has.

## Explicit positions

An explicit position is checked strictly in the encoding it was written in,
then converted to the encoding the server negotiated.

```yaml
line: 0
character: 3
encoding: utf-16   # the default; also utf-8 or utf-32
```

Strict means lspdev does not clamp. The specification lets a server clamp a
character past the end of a line, but a test that names such a position has
a typo, so lspdev reports it with exit class 2 instead. These fail:

- a line past the end of the document
- a character past the end of its line
- a character that lands inside a code point, such as UTF-16 character 2 in
  `a🎉b`, which is between the two halves of the emoji's surrogate pair

## UTF-16 pitfalls

Most position bugs in language servers come from counting columns in the
wrong unit. These are the cases worth putting in a fixture:

- **Astral characters.** `🎉` and `𝄞` are one code point but two UTF-16
  units and four UTF-8 bytes. A server that counts runes is off by one after
  each of them.
- **Grapheme clusters.** `👋🏽` looks like one character but is two code
  points, four UTF-16 units, and eight UTF-8 bytes. Nothing in LSP counts
  graphemes.
- **Accented letters.** `é` is one UTF-16 unit but two UTF-8 bytes. A server
  that counts bytes drifts on ordinary European text, long before it sees an
  emoji.
- **CRLF.** `\r\n` ends one line. A position never points between the two
  bytes, and a range that covers the break ends at character 0 of the next
  line.

See [Documents and position encodings](../reference/documents.md) for how
lspdev counts each encoding and applies edits.
