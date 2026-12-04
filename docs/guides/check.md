---
description: "Run the built-in probe battery against a language server and get a spec-cited conformance report, with no scenario files."
---

# Check LSP conformance with zero authoring

`lspdev check` drives a server through the whole lifecycle with no
scenario files. It probes each capability the server advertises and
reports every violation with the spec section it breaks and a severity
taken from the spec wording.

Point it at a directory of real source files and the server's command:

```bash
lspdev check --workspace ./examples -- gopls serve
```

## Pick a workspace

`check` opens every text file under `--workspace`, up to 50 of them, so
pick a small directory that looks like the code your users write. A few
files that use the language's features beat a large tree. Use
`--include '*.go'` when the directory holds other files too.

Files are probed at a few identifiers, at line starts, and at the end of
the file. When you want a probe at a particular spot, such as inside a
string or after an emoji, put a [marker](positions.md) there:

```text
let total = {|after}count + 1   # 🎵 {|emoji}x
```

`check` strips the markers before it opens the file and probes at each
one first.

## Read the report

The first part of each cell says what was probed:

```text
Checked my-server 1.4.0 as vscode, LSP 3.17, utf-16: 4 files, 140 requests
  exercised    hoverProvider                       textDocument/hover        16
  exercised    codeActionProvider                  textDocument/codeAction   9 (2 failed)
  not-reached  codeActionProvider.resolveProvider  codeAction/resolve        no code action needed resolving
  skipped      workspace.fileOperations.didRename  workspace/didRenameFiles  check does not create, rename, or delete files
  code actions: 3 applied in the sandbox, 1 refused
    refused "Organize imports": file:///.../main.go: version 3 is stale; the document is at version 4
```

A `not-reached` line means your workspace gave that capability nothing to
work on. Add a file that does. A refused code action is worth a look
even when no rule fires, because an editor would refuse it too.

The violations follow, in the [report format](../reference/conformance-rules.md#what-a-violation-records):

```text
error   LSP-SEM-001 #41 server textDocument/definition file:///.../emoji.lab /result/range: range 0:3-0:4 does not address file:///.../emoji.lab at version 1: start inside-code-point
  https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#position
37 rules, LSP 3.17: 1 errors, 0 warnings, 0 info
```

Each one names the frame by its sequence number, the side that sent it,
and a JSON pointer into it, so you can find it in a
[recording](recordings.md).

## Gate CI on it

`check` exits 20 when a violation reaches `--fail-on`, which is `error`
by default. Warnings and info are printed but do not fail the run until
you ask:

```bash
lspdev check --fail-on warning --workspace testdata -- ./bin/my-server
```

To run the same check for several editors and both LSP versions, repeat
the flags:

```bash
lspdev check --client vscode --client neovim --client minimal --spec all -- ./bin/my-server
```

For code scanning, write SARIF and upload it:

```bash
lspdev check --format sarif -- ./bin/my-server > lsp.sarif
```

Every matrix cell becomes its own SARIF run with a category
(`automationDetails.id`), so code scanning accepts a multi-cell log.

When a rule fires on something you have decided to live with, allow it
by ID with `--allow LSP-SEM-008`, or suppress it for some files with the
[suppression rules](../reference/conformance-rules.md#allow-lists-and-suppression).

## What check cannot see

`check` behaves like a careful client. It never sends a request before
`initialize` or after `shutdown`, and it never exits without shutting
down first, so the rules about how a server handles a misbehaving client
cannot fire. [Scenarios](testing.md) can do those things on purpose. It
also never creates, renames, or deletes files, so file operation
capabilities are listed as skipped.

The full flag list is on the [reference page](../reference/cli/check.md).
