---
description: "Install lspdev, point it at a language server, and read the conformance report as text and as SARIF."
---

# Check your first language server

This tutorial installs lspdev, runs `lspdev check` against a small language
server, breaks that server on purpose, reads the report, and writes the same
findings as SARIF for code scanning. It takes about five minutes.

You need Go 1.27. Installing lspdev on its own is one command,
`go install github.com/phillarmonic/lspdev/cmd/lspdev@latest`. The lab server
used here ships in the repository, so this walkthrough builds both from a
checkout.

## 1. Build lspdev and the lab server

```bash
git clone https://github.com/phillarmonic/lspdev
cd lspdev
go build -o bin/lspdev ./cmd/lspdev
go build -o bin/lablsp ./testdata/servers/lablsp
```

The lab server speaks a toy language and follows LSP 3.17 to the letter
unless you ask it to break a rule. [The lab server](../contributing/lab-server.md)
describes it in full.

## 2. Run a clean check

```console
$ ./bin/lspdev check --workspace testdata/check/lab -- ./bin/lablsp
Checked lablsp 0.1.0 as vscode, LSP 3.17, utf-16: 2 files, 66 requests
  exercised  foldingRangeProvider                     textDocument/foldingRange         2
  exercised  semanticTokensProvider                   textDocument/semanticTokens/full  2
  exercised  diagnosticProvider                       textDocument/diagnostic           2
  ...
  exercised  hoverProvider                            textDocument/hover                10
  exercised  renameProvider                           textDocument/rename               6
  ...
  code actions: 4 applied in the sandbox, 0 refused
37 rules, LSP 3.17: 0 errors, 0 warnings, 0 info
$ echo $?
0
```

You wrote nothing. `check` read the capabilities the server advertised, opened
the two files under `--workspace`, sent each advertised request at sample
positions, applied the code actions to an in-memory copy, and shut the server
down. Every frame in both directions went past 37 rules.

The first line names the server, the [client profile](../guides/client-profiles.md)
lspdev played, the LSP version, and the position encoding the two sides agreed
on. Each `exercised` line counts the requests sent for one capability.

## 3. Break the server

List what the lab server can get wrong:

```bash
./bin/lablsp --list-faults
```

Pick one that a real server could ship: a quick fix whose two edits overlap. An
editor refuses to apply such an edit, so the user clicks the fix and nothing
happens.

```console
$ ./bin/lspdev check --workspace testdata/check/lab -- ./bin/lablsp --fault semantic.overlapping-quickfix
Checked lablsp 0.1.0 as vscode, LSP 3.17, utf-16: 2 files, 63 requests
  ...
  code actions: 0 applied in the sandbox, 3 refused
    refused "Fix": changes[.../main.lab]: edits 0 (0:0-0:3) and 1 (0:2-0:5) overlap
error   LSP-SEM-001 #84 server textDocument/codeAction file:///.../emoji.lab /result/0/edit/changes/.../0/range: range 0:0-0:3 does not address file:///.../emoji.lab at version 1 or any recent version: end inside-code-point
  https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#position
error   LSP-SEM-004 #138 server textDocument/codeAction file:///.../main.lab /result/0/edit/changes/.../1: edit 1 (0:2-0:5) overlaps edit 0 (0:0-0:3)
  https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#textEditArray
37 rules, LSP 3.17: 3 errors, 0 warnings, 0 info
lspdev: 3 conformance violation(s) at error or above
$ echo $?
20
```

The fault offers the same quick fix in both files, so one bug trips two rules:
the overlap in `main.lab`, and in `emoji.lab` a range that ends inside a
multi-byte character. The second `LSP-SEM-004` line, at frame 138, is the
other copy of the overlap.

## 4. Read the violation

| Part | Meaning |
| --- | --- |
| `error` | The severity. The rule enforces a MUST, so it is an error |
| `LSP-SEM-004` | The rule ID. `lspdev rules` lists every rule |
| `#138` | The frame's sequence number in the session |
| `server` | Which side sent the frame |
| `textDocument/codeAction` | The method |
| `/result/0/edit/...` | A JSON pointer to the offending value |
| The link | The section of the specification the frame breaks |

The run exits 20, the `protocol` class. CI fails on the number, with no text
to parse. The [CLI reference](../reference/cli/index.md#exit-classes) lists
every class.

## 5. Write the report as SARIF

Add `--format sarif` and redirect stdout. The findings go to the file, the
one-line summary still goes to stderr, and the exit class is unchanged:

```console
$ ./bin/lspdev check --workspace testdata/check/lab --format sarif -- ./bin/lablsp --fault semantic.overlapping-quickfix > lsp.sarif
lspdev: 3 conformance violation(s) at error or above
$ echo $?
20
```

`lsp.sarif` is a SARIF 2.1.0 log with one run per client-profile and LSP
version cell. Each run names itself in `automationDetails.id`, so code
scanning keeps the cells apart. This excerpt is trimmed to one result:

```json
{
  "$schema": "https://json.schemastore.org/sarif-2.1.0.json",
  "version": "2.1.0",
  "runs": [
    {
      "tool": {
        "driver": {
          "name": "lspdev",
          "version": "0.1.0",
          "informationUri": "https://phillarmonic.github.io/lspdev/reference/conformance-rules/",
          "rules": ["... 37 rule descriptors ..."]
        }
      },
      "results": [
        {
          "ruleId": "LSP-SEM-004",
          "level": "error",
          "message": {"text": "edit 1 (0:2-0:5) overlaps edit 0 (0:0-0:3)"},
          "locations": [
            {"physicalLocation": {"artifactLocation": {"uri": "file:///.../main.lab"}}}
          ],
          "properties": {
            "from": "server",
            "method": "textDocument/codeAction",
            "path": "/result/0/edit/changes/.../1",
            "seq": 138,
            "spec": "3.17"
          }
        }
      ],
      "automationDetails": {"id": "lspdev/vscode/3.17"},
      "properties": {"clientProfile": "vscode", "spec": "3.17"}
    }
  ]
}
```

The rule descriptors carry each rule's spec link and default level, so a code
scanning viewer shows the same citation the terminal did. `properties.seq`
is the frame number from the text report, and `artifactLocation.uri` names the
file the edit applied to.

Upload it from a workflow with `github/codeql-action/upload-sarif@v4`; the
[SARIF step](../guides/github-actions.md) has the job, permissions, and the
`if: always()` that still uploads when the check fails.

## 6. Point it at your server

Replace the lab server with yours, and the workspace with a few files that
look like your users' code:

```bash
./bin/lspdev check --workspace ./examples -- my-server --stdio
```

Then try other editors and the newer spec in one run:

```bash
./bin/lspdev check --client vscode --client neovim --spec all --workspace ./examples -- my-server --stdio
```

## Next

- [Check LSP conformance with zero authoring](../guides/check.md) covers
  workspaces, markers, allow lists, and SARIF in more detail.
- [Write declarative language server tests](../guides/testing.md) locks the
  answers your server gives, not just their shape.
- [Run lspdev in GitHub Actions](../guides/github-actions.md) gates pull
  requests on both.
