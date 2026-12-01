---
description: "How lspdev collects push and pull diagnostics, keeps unchanged pull results, and decides when a server's diagnostics have settled, with the knobs for tuning the wait."
---

# Test published diagnostics

A server reports diagnostics in one of two ways. With push, it sends
`textDocument/publishDiagnostics` whenever it likes. With pull, the
client asks through `textDocument/diagnostic` or `workspace/diagnostic`.
lspdev collects both into one store, keyed by document URI. Anything
that asserts on diagnostics, such as a scenario step, a `check` probe,
or a `go test` helper, reads from that store, so it never has to know
which model the server uses.

!!! note "Commands and scenario steps"

    The store and the settle logic described here are in place. The
    command flags and scenario fields that expose them arrive with those
    commands, and this page will show them then.

## What the store keeps

Each document has one entry:

| Field | Meaning |
| --- | --- |
| `diagnostics` | The current list. An empty push clears it. |
| `version` | The document version the list belongs to. See below. |
| `source` | `push`, `pull`, or `workspace`: how the list last arrived. |
| `resultId` | The pull result id, sent back as `previousResultId` next time. |
| `reports` | Every report for the document, including unchanged ones. |
| `unchanged` | How many pulls answered "unchanged". |

The version comes from different places depending on the source. A push
uses the `version` the server put in `publishDiagnostics`. A document pull
records the version the document had when lspdev sent the request. A
workspace report uses the version named in the report itself.

## Push

A push replaces the document's list. A server that leaves `version` out
of its pushes still works, but then lspdev cannot tell an old list from a
new one. A wait for a specific version (below) accepts an unversioned list
as the answer, and the quiet period then decides when it has settled.
Publishing the version is optional in the spec, but tests are far more
reliable when the server does it.

## Pull, and unchanged results

lspdev sends the last `resultId` it saw for a document as
`previousResultId`. When the server answers with an `unchanged` report,
lspdev keeps the diagnostics it already holds, marks them confirmed, and
counts the report. It does not clear them. An unchanged report that names
a result id lspdev never received, or a different one from the id it
holds, is an error: the server is claiming the client has a result it
does not have.

A full report can also carry `relatedDocuments`. lspdev applies those
together with the main document, and if any of them is invalid it applies
none of the report.

`workspace/diagnostic` sends every stored result id and a
`partialResultToken`. Servers that stream their answer as `$/progress`
partial results have each batch applied as it arrives. The final
response, which may be empty after streaming, is applied last. An
unchanged item keeps its document's diagnostics, just as a document pull
does.

## When diagnostics have settled

Servers publish diagnostics when they are ready, often several times
after one edit: a fast syntax pass, then a slower semantic pass once
indexing ends. Asserting on the first publish makes a test flaky. lspdev
therefore waits until diagnostics have **settled**:

```mermaid
flowchart TD
  start([wait]) --> progress{work-done progress<br/>still running?}
  progress -- yes --> event[wait for the next change]
  progress -- no --> uri{waiting for a document<br/>and it has no diagnostics?}
  uri -- yes --> event
  uri -- no --> version{waiting for a version<br/>and it doesn't match?}
  version -- yes --> event
  version -- no --> quiet{quiet period passed<br/>since the last change?}
  quiet -- no --> timer[wait for the next change<br/>or the end of the quiet period]
  quiet -- yes --> done([settled])
  event --> progress
  timer --> progress
```

A change is a push, a full pull result, or a work-done progress token
starting or ending. Each one restarts the quiet period. An unchanged pull
result isn't a change, because nothing the server reports has moved.

| Setting | Default | Use it when |
| --- | --- | --- |
| quiet period | 250ms | The server publishes in several passes with gaps longer than the default. Raise it to just above the largest gap. |
| document | none | You assert on one file. The wait doesn't end before that file has diagnostics. |
| version | none | You just edited the file. The wait ignores lists for older versions. |
| ignore progress | off | The server keeps a progress token open for its whole life, so progress never ends. |

The overall time limit comes from the command's timeout. When it runs out
first, the error names the condition that was still unmet, for example
`diagnostics for file:///w/a.lab have version 3, want version 4`. That
tells you whether the server is slow, skipped a version, or never
published at all.

## Spec versions

Pull diagnostics exist in both LSP 3.17 and 3.18. In 3.18 a diagnostic's
`message` may be `MarkupContent` as well as a plain string. lspdev stores
whichever the server sent.
