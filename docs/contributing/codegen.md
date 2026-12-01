---
description: "How lspdev generates its Go LSP 3.17 and 3.18 types from the official metaModel, how or-types and optional fields are encoded, and how to regenerate."
---

# Protocol code generation

Every LSP message shape lspdev knows comes from the official `metaModel.json`
for each specification version. Nothing in `internal/protocol/lsp317` or
`internal/protocol/lsp318` is written by hand: the generator reads the vendored
metaModel and writes the `*_gen.go` files.

```mermaid
flowchart LR
  data["internal/metamodel/data<br/>3.17 and 3.18 metaModel.json"] --> model["internal/metamodel<br/>decoded Model"]
  model --> gen["internal/metamodel/gen<br/>Generate"]
  gen --> cmd["gen/cmd/protogen"]
  cmd --> p317["internal/protocol/lsp317/*_gen.go"]
  cmd --> p318["internal/protocol/lsp318/*_gen.go"]
  rt["internal/protocol<br/>Nullable, matchers, method table"] -.-> p317
  rt -.-> p318
```

## Regenerating

```bash
go generate ./internal/protocol/...
```

Each version package carries its own `//go:generate` line in `doc.go`, so the
command above touches only the protocol packages. `go generate ./internal/...`
also rebuilds the requirement catalog and needs `LSPDEV_SPEC_ROOT` pointing at
a language-server-protocol checkout at the vendored commit:

```bash
LSPDEV_SPEC_ROOT=../language-server-protocol go generate ./internal/...
git diff --exit-code internal/protocol
```

`TestGenerationIsDeterministicAndCurrent` in `internal/metamodel/gen`
generates every version twice and compares the result with the committed
files, so `go test ./...` fails if someone edits a generated file or changes
the generator without regenerating.

## What each file holds

| File | Contents |
| --- | --- |
| `structures_gen.go` | One struct per metaModel structure, structure literal, and `and` type, with a `Shape` describing its members. |
| `enums_gen.go` | One named type per enumeration, its constants, and `IsKnown`. |
| `aliases_gen.go` | Go type aliases for metaModel aliases that are not or-types, such as `DocumentSelector` and `LSPAny`. |
| `ortypes_gen.go` | One sum type per or-type with two or more non-null variants. |
| `methods_gen.go` | `Version`, a typed `Method<Name>` descriptor per request and notification, and the `Methods` table. |

## How metaModel types map to Go

| metaModel | Go |
| --- | --- |
| `string`, `RegExp` | `string` |
| `integer`, `uinteger`, `decimal` | `int32`, `uint32`, `float64` |
| `URI`, `DocumentUri` | `protocol.URI`, `protocol.DocumentURI` |
| `boolean` | `bool` |
| `T[]` | `[]T` |
| `{ [key: K]: V }` | `map[K]V` |
| `[uinteger, uinteger]` | `[2]uint32` |
| `T \| null` | `protocol.Nullable[T]` |
| `A \| B` | a generated sum type with a `Value any` field |
| `LSPAny` | `jsontext.Value`, kept as raw JSON |
| `null` alone (such as the `shutdown` result) | `protocol.Null` |
| no params (such as `exit`) | `protocol.NoParams` |

Structures are flattened: the properties of everything a structure `extends`
or mixes in are copied into its struct, parents first. A property redeclared
lower in the hierarchy replaces the inherited one in place. A name that starts
with an underscore, such as `_InitializeParams`, becomes
`InitializeParamsBase`.

Anonymous types are named after where they appear. The or-type of
`Hover.contents` becomes `HoverContents`, the result of `textDocument/definition`
becomes `TextDocumentDefinitionResult`, and a structure literal inside an
or-type becomes `<Name>Literal<N>`.

### Optional fields

An optional property must round-trip exactly: `"isPreferred": false` and a
missing `isPreferred` are different messages. So optional scalars, enums,
structures, and tuples are pointers with `omitzero`. Slices, maps, sum types,
`Nullable`, and `LSPAny` stay values, because their zero value already means
absent: a nil slice is omitted while an empty one encodes as `[]`.

`protocol.Nullable[T]` tells three states apart. The zero value is absent,
`protocol.NullOf[T]()` is an explicit `null`, and `protocol.Some(v)` holds a
value. A required nullable property encodes absent as `null`.

### Or-types

A sum type holds its variant in `Value`. Encoding checks that `Value` holds one
of the listed Go types and returns a `*protocol.VariantError` otherwise.

Decoding scores every variant against the raw JSON and keeps the best fit,
taking the first listed variant on a tie:

- A scalar variant matches values of its JSON kind. `integer` and `uinteger`
  also check the range.
- An enumeration scores higher for a value it defines than for a custom one.
- A structure needs all its required members, and members typed as a string
  literal must hold that literal, which is how `CreateFile`, `RenameFile`, and
  `DeleteFile` are told apart by `kind`. A structure with no unknown members
  scores higher, which is how a `TextEdit` is told from an
  `AnnotatedTextEdit`.
- An array scores as its weakest element.

A value that fits no variant fails with a `*protocol.VariantError`.

## The method table

`Methods` lists every request and notification in metaModel order with its
direction, `reflect.Type` for params, result, partial result, error data, and
registration options, its registration method, and the version it appeared
in. Shape and capability rules look messages up in it:

```go
m, ok := lsp318.Methods.Lookup("textDocument/hover")
// m.Params is HoverParams, m.Result is protocol.Nullable[Hover]
```

The typed descriptors carry the same types at compile time:

```go
var hover protocol.RequestType[lsp318.HoverParams, protocol.Nullable[lsp318.Hover]] = lsp318.MethodTextDocumentHover
```

3.17 and 3.18 are separate packages. A method that exists only in 3.18, such
as `workspace/textDocumentContent`, has no entry in `lsp317.Methods`.

## Tests

- `internal/protocol/testdata/samples` holds initialize, hover, codeAction,
  publishDiagnostics, definition, progress, and shutdown messages. Each one
  is decoded into the type the method table names and encoded again for both
  versions, and the RFC 8785 canonical bytes must be identical.
- `TestEveryMessageHasTypes` checks that every request and notification in
  each metaModel has a params type, and every request a result type.
- `TestOrTypesPickTheRightVariant` checks which Go type decoding chooses, not
  just that bytes survive.
