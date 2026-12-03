---
description: "How each scenario matcher compares a server's answer: exact, subset, JSON path, schema, golden files, latency, conformance, and the LSP-aware matchers for hovers, diagnostics, locations, labels, symbols, and edited files."
---

# Assertions

An assertion compares one step's answer with what the scenario expects.
Every assertion holds exactly one matcher. The loader checks each
matcher's shape before the server starts (see
[Scenario format](scenario-format.md#assertions)), so a run only fails
because of what the server said.

```mermaid
flowchart LR
    step[Step result] --> path{path?}
    path -- "generic matcher" --> value[Value at the path]
    path -- "LSP-aware matcher" --> shape[Result read as hover,<br/>diagnostics, locations, ...]
    value --> cmp[Compare]
    shape --> cmp
    cmp -- pass --> ok[ok]
    cmp -- fail --> report[Message + diff]
```

A failure always says why in one line, and adds a diff or a list when
that is clearer:

```text
equals $.contents: values differ
  --- expected
  +++ actual
  @@ -1,4 +1,4 @@
   {
  -  "kind": "plaintext",
  +  "kind": "markdown",
     "value": "let x = 1"
   }
```

## Paths

A path starts with `$`, the whole result, and goes down with `.name`,
`['name']`, `[0]`, and the wildcards `.*` and `[*]`. With no wildcard, a
path names one value, and an assertion on a value that does not exist
fails. With a wildcard, the path names the list of values it matches,
which may be empty. `count` on `$.items[*].label` counts the labels.

## Generic matchers

| Matcher | How it compares |
| --- | --- |
| `equals` | Same JSON value. Numbers compare as numbers, objects ignore member order, `null` is a value. |
| `subset` | Every member of an expected object is present and matches. Every element of an expected array matches a different actual element, in any order. |
| `contains` | A string contains the substring, or an array has an element that matches the expected value as a subset. |
| `matches` | A string matches the regular expression, using Go's RE2 syntax. |
| `exists` | The path names a value (`true`) or names nothing (`false`). |
| `count` | The size of an array or object, or the number of values a wildcard path matches. |
| `schema` | The value validates against a JSON Schema, given inline or as a file path relative to the suite. |
| `range` | The value is an LSP range equal to the marker or anchor. `path` defaults to `$.range`. |

Every generic matcher reads its value at `path`, and `path` sits beside
the matcher rather than inside it:

```yaml
- path: $.items[*].label      # count what the wildcard path matched
  count: 2
- path: $.contents.value      # the text contains this substring
  contains: "let x = 1"
- path: $                     # the whole result is null
  equals: null
```

`count: {path: "$", value: 1}` is not a shape the loader reads: it
reports that `count` is an integer beside `path`.

`subset` matches array elements as a whole, so two expected elements can
never be satisfied by the same actual one. Even when the first expected
element could take any of several actual ones, the matcher finds an
assignment that works for all of them if one exists.

`equals` and `golden` take `ignore`, a list of paths to remove from both
sides before comparing. Use it for values that legitimately change, such
as a build-specific `detail`.

## Golden files

`golden` stores a value as JSON in a file next to the suite. lspdev writes
golden JSON one way only: indented by two spaces, object members sorted by
name, and ending in a single newline. The same value always gives the
same bytes, however the server ordered its members, so a golden file only
changes in review when the answer changed.

A missing golden file fails with a hint to run with `--update`. Under
update, a missing or different file is written and the assertion passes,
reporting `created` or `updated`. A file that already matches is never
rewritten. `text: {golden: ...}`, `files`, and `after` follow the same
rules for text: the hover text plus a newline, or the edited documents
byte for byte.

## Step matchers

`latency` passes when the step finished within the duration. It is a
budget on a single step, measured from the request to its answer.

`no_violations: true` passes when no conformance rule fired on the
messages the step caused. A failure lists each violation as severity,
rule, method, and message.

## LSP-aware matchers

These read the result as the LSP type the operation returns, so they work
whatever optional shape the server chose.

### text

Reads hover contents (MarkupContent, a MarkedString, or a list of them),
or the active signature of signature help with its documentation. A
language-tagged MarkedString becomes a fenced code block, and list parts
are separated by a blank line, the way clients render them. The text is
then normalized: line endings become LF, trailing spaces go, and runs of
blank lines collapse to one. `equals`, `contains`, `matches`, and `golden`
compare that normalized text.

### diagnostics

Reads a list of diagnostics, `publishDiagnostics` params, or a full pull
report. Each expected item is matched to a different diagnostic that
satisfies every field it sets:

| Field | Matches |
| --- | --- |
| `range` | the exact range |
| `at` | any range that covers the position |
| `severity` | `error`, `warning`, `information`, or `hint` |
| `code` | the code as text, so `7` matches the number 7 |
| `source` | the exact source |
| `message` | a substring of the message |
| `message_matches` | a regular expression on the message |
| `tags` | each tag is present: `unnecessary`, `deprecated` |
| `related` | each related item matches a different `relatedInformation` entry by document, range, and message substring |

With `exact: true`, diagnostics no item claimed fail the assertion as
unexpected. The failure lists what was expected and not found, what was
unexpected, and everything the server reported:

```text
diagnostics: 1 expected not found
  expected, not found:
    - 0:4-0:5, severity error
  the server reported 2:
    - 1:15-1:16 error undefined: z is not defined (lab) [unnecessary]
    - 0:0-0:3 warning 7: style
```

An `unchanged` pull report fails: it has no diagnostics to compare.

### locations

Reads `null`, a Location, or a list of Locations or LocationLinks. Each
expected `{doc, range}` must match a different returned location. For a
LocationLink, either the target selection range or the full target range
may match. Positions are resolved in the encoding the server negotiated.

### labels

Reads completion items or a CompletionList, document symbols with their
children, symbol information, code actions, commands, and code lenses, by
the name a user sees: `label`, `name`, `title`, or the command's title.

| Field | Passes when |
| --- | --- |
| `include` | every label is present |
| `exclude` | no label is present |
| `order` | the labels appear in this order, with others allowed between them |
| `kinds` | each named label has this kind, such as `variable` or `function` |

Completion items are ordered the way a client shows them: by `sortText`,
falling back to the label. Kinds are CompletionItemKind names for
completion and SymbolKind names for symbols.

### symbols

Matches document symbols as a tree. Each expected symbol, by `name` and
optionally `kind`, `detail`, and `range`, must match a different symbol at
its level, and its `children` must match that symbol's children. A
SymbolInformation's location range stands in for `range`. A failure names
each missing symbol by its path, such as `Lab > x (field)`, and prints the
tree the server returned.

### files

Compares documents in the workspace, after an applied edit, with golden
files byte for byte. Every document named is checked, and a failure shows
a unified diff for each that differs.

### after

Compares the whole workspace with a golden directory, relative to the
suite, that holds every file the workspace should have. A file the edit
changed, one it should have created, and one it should not have created
all fail, each named with what happened (`modified`, `missing`, or
`extra`) and shown as a unified diff:

```text
after: the workspace differs from golden directory golden/define-z: main.lab (modified)
  --- golden/main.lab
  +++ workspace/main.lab
  @@ -1,2 +1,2 @@
  -let z = 1
  +let z = 0
   let y = z + 1
```

Under `--update` the directory is rewritten to match the workspace
exactly, including removing files it no longer has.

## Expected errors

`expect_error` passes only when the server answers with a JSON-RPC error.
A `code` must be equal, and a `message` must be a substring of the error's
message. A result where an error was expected fails, saying so.
