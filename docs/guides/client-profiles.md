---
description: "Run checks and scenarios as VS Code, Neovim, Zed, LSP4IJ, Helix, or a minimal or maximal client. Where each profile came from, how they differ, and how they are trimmed to LSP 3.17 or 3.18."
---

# Test against editor client profiles

A server sees the editor only through the `capabilities` object in
`initialize`. It uses that object to decide whether hover comes back as
Markdown or plain text, whether a rename can be a versioned
`documentChanges` edit, and which position encoding to use. A server that
works in one editor can break in another just because the second editor
advertised less. lspdev therefore ships seven client profiles and can run
the same check or scenario under any of them, for either spec version.

| Profile | Client | Captured from | How |
| --- | --- | --- | --- |
| `minimal` | none | hand-written | Every capability absent |
| `maximal` | none | LSP 3.18 metaModel | Generated: everything enabled |
| `vscode` | Visual Studio Code | vscode-languageclient 11.0.1 | Run from the npm package |
| `neovim` | Neovim | v0.12.6 | Run from the release binary |
| `zed` | Zed | v1.30.2 | Transcribed from source |
| `lsp4ij` | LSP4IJ (JetBrains IDEs) | 0.30.1 | Transcribed from source |
| `helix` | Helix | 25.07.1 | Transcribed from source |

`vscode` is the default. Each profile file in
`internal/clientprofile/profiles/` records the client, the release, a
link to the code it came from, the capture method, and notes on settings
that change what the client sends.

## How the profiles differ

These are the differences that most often change a server's answers:

| | minimal | vscode | neovim | zed | lsp4ij | helix |
| --- | --- | --- | --- | --- | --- | --- |
| Position encodings | UTF-16 (implied) | utf-16 | utf-8, utf-16, utf-32 | utf-16 | utf-16 | utf-8, utf-32, utf-16 |
| Hover formats | plain text (implied) | markdown, plaintext | markdown, plaintext | markdown | markdown, plaintext | markdown |
| Versioned `documentChanges` | no | yes | no | yes | yes | yes |
| Completion resolve | none | documentation, detail, additionalTextEdits | additionalTextEdits, command, documentation | additionalTextEdits, command, detail, documentation | documentation, detail, additionalTextEdits | documentation, detail, additionalTextEdits |
| Code action resolve | none | edit, command | edit, command | kind, diagnostics, isPreferred, disabled, edit, command | edit | edit, command |
| Pull diagnostics | no | yes | yes | yes | yes | no |
| Semantic tokens | no | full with delta, range | full with delta, range | full with delta | full only | no |
| `workspace/applyEdit` | no | yes | yes | yes | yes | yes |

Neovim offers UTF-8 first, so a server that picks the client's first
choice answers it in UTF-8 columns. Helix and Zed only accept Markdown
hovers. `minimal` is useful for checking that a server still works when
the client claims nothing, which the spec says a server must treat as
"unsupported".

`maximal` turns on every optional capability in the metaModel: booleans
are true, every enumeration is listed in full, and each "boolean or
options" choice takes the options object. It leaves free-form string
lists such as `resolveSupport.properties` empty, because the metaModel
doesn't say which values exist, and it leaves out `experimental`. The file
is generated, so regenerate it rather than editing it:

```bash
go generate ./internal/clientprofile
```

A test fails if the committed file no longer matches the metaModel.

## Spec versions

A profile is stored once, as the client sends it. When lspdev runs a
profile against a spec version, it first trims away whatever that
version's metaModel doesn't define. A 3.17 run therefore never advertises
a 3.18-only capability. Each profile is then validated in strict mode
against that version's `ClientCapabilities`, and the test suite requires
zero violations for every profile and version.

```mermaid
flowchart LR
  file["Profile file<br/>(as the client sends it)"] --> trim["Trim to the spec version"]
  trim --> merge["Merge your overrides"]
  merge --> check{"Valid<br/>ClientCapabilities?"}
  check -- yes --> init["initialize"]
  check -- no --> fail["Exit 2: usage/config"]
```

Trimming for 3.17 removes these properties, all of which only exist in
3.18:

| Profile | Removed for 3.17 |
| --- | --- |
| `vscode` | `workspaceEdit.metadataSupport`, `workspaceEdit.snippetEditSupport`, `workspace.textDocumentContent`, `textDocument.filters`, `completionList.applyKindSupport`, `signatureInformation.noActiveParameterSupport`, `codeAction.documentationSupport`, `codeAction.tagSupport`, `codeLens.resolveSupport`, and the publish-diagnostics style fields on `textDocument.diagnostic` |
| `neovim` | `textDocument.diagnostic.relatedInformation`, `tagSupport`, and `dataSupport`; `signatureInformation.noActiveParameterSupport`; `codeLens.resolveSupport` |
| `zed` | `workspaceEdit.snippetEditSupport`, `textDocument.diagnostic.markupMessageSupport`, `textDocument.filters` |
| `lsp4ij` | `workspace.textDocumentContent` |
| `helix` | nothing |

No profile loses anything for 3.18.

## Matrix runs

!!! note "Arriving with the commands"

    The profiles and the matrix expansion are in place. The `--profile`
    and `--spec` flags arrive with the `inspect`, `check`, and `test`
    commands, and this section describes how those commands will read
    them.

Commands that take `--profile` and `--spec` accept several values and
the word `all`. They run every profile with every version, one profile
at a time:

```bash
lspdev check --profile vscode --profile neovim --spec all -- xdrun cmd:lsp
lspdev test --profile all scenarios/ -- pog --lsp
```

With neither flag, a run is `vscode` against 3.17. Repeated values run
once, and an unknown profile or version is a usage error (exit 2).

## Overrides

To test what a server does when one capability changes, layer a JSON
merge patch (RFC 7396) over the profile. Objects merge member by member,
`null` removes a member, and any other value replaces it:

```json
{
  "general": { "positionEncodings": ["utf-16"] },
  "textDocument": { "hover": null }
}
```

That patch turns Neovim into a UTF-16-only client with no hover support.
Patches apply in the order you give them, after trimming. The result must
still be a valid `ClientCapabilities` for the spec version. A wrong type,
such as `"contentFormat": "markdown"` instead of a list, stops the run
before lspdev starts the server, with an exit 2 error naming the JSON
Pointer at fault. A property the spec doesn't define is kept, so you can
probe a server with a proposed capability.

## Known deviations

- LSP4IJ 0.30.1 sends `general.staleRequestSupport` without
  `retryOnContentModified`, which the spec requires. LSP4J leaves the
  list null and drops it from the JSON. The profile adds an empty list,
  which means the same thing.
- Some captures depend on settings. Neovim registers file watching
  dynamically only on macOS and Windows. Zed sends pull-diagnostic
  capabilities only when pull diagnostics are on, which is the default.
  Helix's snippet support follows `editor.lsp.snippets`. The notes in
  each profile file say which value the profile uses.
- Editor plugins extend these objects. VS Code extensions often register
  proposed features, and Neovim completion plugins rewrite
  `textDocument.completion`. If you need one of those shapes, add an
  override.
