---
description: "How lspdev checks every LSP message against the official 3.17 or 3.18 metaModel, the violation kinds it reports, and how it explains a value that fits no branch of an or-type."
---

# Shape validation

Before any feature-level rule runs, lspdev checks the shape of every message
against the metaModel of the specification version in use. The check reads
the raw JSON token by token. It never decodes into Go structs first, so it
sees exactly what the server sent: extra members, nulls, numbers out of range,
and values no generated type could hold.

## What a violation looks like

Each violation names the place in the message with a JSON Pointer
([RFC 6901](https://www.rfc-editor.org/rfc/rfc6901)), the kind of mismatch,
its severity, and the type expected there.

```json
{
  "path": "/documentChanges/0",
  "kind": "no-matching-variant",
  "severity": "error",
  "expected": "TextDocumentEdit | CreateFile | RenameFile | DeleteFile",
  "branch": "CreateFile",
  "message": "value matches no branch of TextDocumentEdit | CreateFile | RenameFile | DeleteFile",
  "cause": {
    "path": "/documentChanges/0/kind",
    "kind": "literal-mismatch",
    "severity": "error",
    "expected": "\"create\"",
    "message": "expected \"create\", got \"crate\""
  }
}
```

The path is relative to the part being checked: the params of a request or
notification, or the result of a response. A `/` or `~` inside a member name
is escaped as `~1` or `~0`, so `col/umn` becomes `/col~1umn`.

## Violation kinds

| Kind | Severity | Example |
| --- | --- | --- |
| `missing-property` | error | `Position` without `character` |
| `wrong-type` | error | `"line": "1"` where a `uinteger` belongs |
| `out-of-range` | error | `"line": -1`; a `uinteger` above 2^31 - 1; `"version": 1.5` for an `integer` |
| `unknown-enum-value` | error | `"severity": 9` (`DiagnosticSeverity` allows no custom values) |
| `literal-mismatch` | error | `"kind": "crate"` in a `CreateFile` |
| `null-not-allowed` | error | `"start": null` in a `Range`, or `null` for an optional property, which the specification spells `x?: T`, not `x: T \| null` |
| `unknown-property` | info, or error in strict mode | `"x": 1` in a `Position` |
| `wrong-length` | error | `[1]` for a `[uinteger, uinteger]` tuple |
| `no-matching-variant` | error | `"contents": 5` in a `Hover` |
| `missing-params` | error | `textDocument/hover` without params |
| `unexpected-params` | error | `shutdown` with params |
| `invalid-json` | error | a body that does not parse |

Number ranges follow the specification: `integer` is -2^31 to 2^31 - 1,
`uinteger` is 0 to 2^31 - 1. An integral value written as `1.0` is
accepted.

Unknown properties are informational by default. The specification keeps
structures open so servers can send proposed fields before they are final,
and an unknown member is not an error a client would reject. Strict mode,
which scenarios can turn on, reports them as errors.

## Or-types

A value passes an or-type when any branch accepts it. When none does, lspdev
reports a single `no-matching-variant` violation and explains it with the
closest branch, chosen in this order:

1. A branch whose JSON kind matches beats one that fails on kind. An object
   is closer to a structure than to a string.
2. Among those, the branch with the fewest errors wins.
3. On a tie, the branch listed first in the metaModel wins.

The `cause` is that branch's first mismatch. In the example above all four
branches are objects. `CreateFile` and `DeleteFile` each fail once, on the
`kind` literal, and `CreateFile` is listed first.

An or-type with a single non-null branch, such as the `Hover | null` result
of `textDocument/hover`, is not reported as an or-type. The violation comes
from inside the branch, such as `/range/start/character` missing.

## Versions

3.17 and 3.18 are validated against their own metaModels. A method or type
that exists only in 3.18, such as `workspace/textDocumentContent`, is unknown
to a 3.17 run rather than silently accepted.

## How lspdev tests the validator

- For every request and notification in both versions, lspdev synthesizes
  valid params, results, partial results, and registration options, minimal
  and with every optional property, across several or-type branches and
  enum values. Each must produce zero violations in strict mode and must
  decode into the generated Go types and encode back to the same JSON.
- A corpus in `internal/shape/testdata/violations.json` holds a fixture per
  violation kind that must produce exactly that one violation at the expected
  path.
- A fuzz target feeds arbitrary bytes to the validator against several rich
  types.
