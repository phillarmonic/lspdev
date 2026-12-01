---
description: "Test the POG language server, whose identifiers carry accents, and check that every position is counted in UTF-16 code units."
---

# Test the POG language server

[POG](https://github.com/POGlang/pog) is a programming language written in
Portuguese, and its identifiers carry accents: `saudação`, `$preço`,
`decimalzão`. That makes its language server (`pog --lsp`) a good test of
position handling, because a character such as `ç` is one UTF-16 code unit
but two UTF-8 bytes. A server or client that counts bytes lands every range
after an accent in the wrong place. This tutorial covers the scenario suite in
`testdata/dogfood/pog`, the `go test` wrapper that runs it, and what the
dogfood run found.

## Run the suite

Put `pog` on your `PATH` and run the suite:

```sh
lspdev test testdata/dogfood/pog
```

Or pass the server after `--`:

```sh
lspdev test testdata/dogfood/pog -- /path/to/pog --lsp
```

The suite runs every case as the `minimal` and `vscode` client profiles
against LSP 3.17. It covers hover, definition, references, prepare rename and
rename, document symbols, completion, push diagnostics on a valid and a broken
file, a quick fix applied to the workspace, and formatting.

POG prefixes variables with `$` and uses `{` for blocks, so the suite sets
`markers: {open: "<<", close: ">>"}`.

## Accented identifiers

Most markers in the suite sit after an accented character on the same line,
so a byte-counting answer fails the range comparison. For example,
`saudação.pog` declares:

```text
decimalzão <<[preco_decl>>$preço<<preco_decl]>> = 2.5;
```

`decimalzão` is ten UTF-16 code units but eleven UTF-8 bytes, so the
declaration of `$preço` starts at character 11, not 12, and ends at 17, not
19. The definition, references, and rename cases all assert against that
marker, and the rename case applies the edit and compares the workspace with
`golden/rename-preco`:

```yaml
- rename: {doc: saudação.pog, at: preco_ref, new_name: "$custo", apply: true}
  assert:
    - after: golden/rename-preco
```

An edit applied at the wrong offset would corrupt the accented text around it,
and the golden comparison would show the diff. File names carry accents too
(`saudação.pog`, `bagunça.pog`), which checks that document URIs are
percent-encoded and decoded consistently.

## Run it from go test

`internal/integration/pog_test.go` builds `pog` from a POG checkout and runs
the same suite through `lspdevtest.Run`:

```go
bin := build(t, dir, "./cmd/pog", "pog")
lspdevtest.Run(t, "../../testdata/dogfood/pog", lspdevtest.Command(bin, "--lsp"))
```

The test carries the `integration` build tag, so `xdrun integration` runs it
and `xdrun ci` does not. It looks for the checkout at `~/repos/pog/pog`; set
`LSPDEV_POG_DIR` to point it elsewhere. When the checkout is missing, the test
skips.

## What the dogfood run found

| Finding | What POG did | Verdict |
| --- | --- | --- |
| `LSP-LIFE-004` | Ignored the `exit` notification and kept running after `shutdown`, so `lspdev check` waited out its timeout and killed it. | Server bug, fixed in POG. |
| Duplicate diagnostic | An undefined variable is reported twice: once on the variable, and once more over the whole statement with a different message. | Server quirk. The suite asserts the precise diagnostic and leaves `exact` off. |

POG's positions were correct in every case: every range the suite checks
counts UTF-16 code units, so no conformance rule had to be allowed.
