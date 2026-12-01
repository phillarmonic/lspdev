---
description: "Which LSP 3.17 and 3.18 requirements lspdev checks today, and which it does not yet."
---

# Spec requirement coverage

lspdev keeps a catalog of requirements extracted from the specification and
tracks which ones a rule enforces.

## The requirement catalog

Every sentence of the LSP specification that contains an RFC 2119 keyword is
a requirement with a stable ID. The catalogs are generated from the official
specification markdown at upstream commit `6714b47`, the same commit the
metaModels come from.

| Version | Requirements | MUST / MUST NOT | SHOULD / SHOULD NOT | MAY |
| --- | --- | --- | --- | --- |
| 3.17 | 227 | 50 | 162 | 15 |
| 3.18 | 259 | 57 | 184 | 18 |

An ID has the form `<version>/<anchor>/<keyword>-<n>`, for example
`3.17/shutdown/MUST_NOT-001`. The anchor is the heading the sentence sits
under, so `#shutdown` on the specification page is where to read it. The
number counts that keyword under that heading in document order.

```json
{
  "id": "3.17/shutdown/MUST_NOT-001",
  "keyword": "MUST_NOT",
  "severity": "error",
  "anchor": "shutdown",
  "section": "Shutdown Request (:leftwards_arrow_with_hook:)",
  "file": "_includes/messages/3.17/shutdown.md",
  "text": "Clients must not send any notifications other than `exit` or requests to a server to which they have sent a shutdown request."
}
```

Severity follows the keyword: MUST and MUST NOT are errors, SHOULD and SHOULD
NOT are warnings, MAY is informational.

The specification writes most requirements in lowercase, so `must`, `should`,
and `may` count in any case. `SHALL`, `REQUIRED`, `RECOMMENDED`, and
`OPTIONAL` only count in uppercase, because in lowercase they are ordinary
words ("an optional property"). Sentences inside TypeScript doc comments are
included, since that is where the spec documents interface members.

The catalog text is quoted from the specification, which Microsoft publishes
under Creative Commons Attribution 4.0.

## What the rules cover

A [conformance rule](conformance-rules.md) covers a requirement when it
cites the requirement's ID. These are the numbers today, from
`lspdev coverage --summary`:

| Version | MUST / MUST NOT | SHOULD / SHOULD NOT | MAY |
| --- | --- | --- | --- |
| 3.17 | 11 of 50 | 5 of 162 | 0 of 15 |
| 3.18 | 11 of 57 | 5 of 184 | 0 of 18 |

The covered MUSTs are the ones a server breaks most visibly: every
request gets a response, a response carries a result or an error but not
both, unknown `$/` requests fail with MethodNotFound, text edits never
overlap, folding ranges stay in the document, a symbol's selection range
sits inside its range, completion edits stay on one line around the
cursor, and semantic tokens stay inside their legend. The covered SHOULDs
are the lifecycle answers, before initialize and after shutdown, the exit
code, the rule that a server uses only client features the client
offered, and commands that `executeCommandProvider` lists.

Many rules enforce a sentence the catalog does not extract, such as a
type in the metaModel or a definition in a table. Those rules cite their
section, not a requirement ID, so the counts above understate what is
checked. The shape rules alone validate every message against the
metaModel.

Coverage only goes up. `testdata/coverage/baseline.json` records the
covered IDs, and [`lspdev coverage --baseline`](cli/coverage.md#baselines)
fails CI when a change loses one.
