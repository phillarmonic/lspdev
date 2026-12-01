---
description: "Test the drun language server with an lspdev scenario suite and triage what the conformance checks report."
---

# Test the drun language server

This tutorial points lspdev at a real language server, the one built into
[drun](https://github.com/phillarmonic/drun) (`xdrun cmd:lsp`). It covers the
scenario suite in `testdata/dogfood/drun`, the `go test` wrapper that runs that
suite, and how to triage the spec violations the conformance checks find.

## Run the suite

Put `xdrun` on your `PATH` and run the suite:

```sh
lspdev test testdata/dogfood/drun
```

The suite targets `xdrun cmd:lsp` over stdio and runs every case as the
`minimal` and `vscode` client profiles against LSP 3.17. It covers hover,
completion, definition, document symbols, push diagnostics on a valid and a
broken file, and a request drun does not implement, which is expected to come
back as `-32601`.

drun interpolates variables with `{$name}`, so the suite sets
`markers: {open: "<<", close: ">>"}` to keep the cursor markers from clashing
with the source.

## Run it from go test

`internal/integration/drun_test.go` builds `xdrun` from a drun checkout and
runs the same suite through `lspdevtest.Run`, with the target replaced by the
binary it built:

```go
bin := build(t, dir, "./cmd/xdrun", "xdrun")
lspdevtest.Run(t, "../../testdata/dogfood/drun", lspdevtest.Command(bin, "cmd:lsp"))
```

The test carries the `integration` build tag, so `xdrun integration` runs it
and `xdrun ci` does not. It looks for the checkout at
`~/repos/phillarmonic/drun-sol/drun`; set `LSPDEV_DRUN_DIR` to point it
elsewhere. When the checkout is missing, the test skips.

## Triage the violations

A violation is a lspdev bug, a server bug, or an accepted deviation. Each one
the dogfood run found is listed below with its verdict.

| Rule | What drun does | Verdict |
| --- | --- | --- |
| `LSP-BASE-005` | Omits `result` from a successful response when the answer is empty (hover, definition, `shutdown`). JSON-RPC 2.0 requires `result` on success; an empty answer is `"result": null`. | Server bug, reported upstream. Allowed in the suite. |
| `LSP-SHAPE-004` | Sends `insertTextFormat: 0` on completion items. The enumeration only has `1` (plain text) and `2` (snippet). | Server bug, reported upstream. Allowed in the suite. |

The suite allows both rules so the behaviour cases keep running while the
fixes land upstream:

```yaml
conformance:
  allow: [LSP-BASE-005, LSP-SHAPE-004]
```

Remove a rule from `allow` once drun fixes it, so a regression fails the suite
again.

The run also found two lspdev bugs, both fixed:

- A response with neither `result` nor `error` was dropped instead of reaching
  the waiting call, so every empty answer from drun timed out. lspdev now
  settles such a call with a `null` result and still reports `LSP-BASE-005`.
- drun publishes diagnostics without the optional `version`, and the
  diagnostics wait required one, so it never settled. An unversioned publish
  now satisfies the wait, and the quiet period decides when the list is
  final. See [Diagnostics](../guides/diagnostics.md).
