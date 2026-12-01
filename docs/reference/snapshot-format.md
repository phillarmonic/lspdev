---
description: "The deterministic JSON file lspdev snapshot writes: a language server's capabilities, settled registrations, server info, and position encoding, with fixed ordering."
---

# Snapshot format

A snapshot is a JSON file that records what a language server advertised
to one client profile, under one LSP version.
[`lspdev snapshot`](cli/snapshot.md) writes it, and
[`lspdev diff`](cli/diff.md) reads it. The format is built for
version control: the same server always gives the same bytes, so a
changed line in a diff is a changed interface.

```json
{
  "capabilities": {
    "completionProvider": {
      "resolveProvider": true,
      "triggerCharacters": [".", ":"]
    },
    "hoverProvider": true,
    "semanticTokensProvider": {
      "full": true,
      "legend": {
        "tokenModifiers": ["declaration"],
        "tokenTypes": ["variable", "keyword", "number", "comment"]
      }
    }
  },
  "client": "vscode",
  "incomplete": false,
  "incomplete_reasons": [],
  "position_encoding": "utf-16",
  "registrations": [
    {
      "method": "workspace/didChangeWatchedFiles",
      "options": {"watchers": [{"globPattern": "**/*.lab"}]}
    }
  ],
  "schema_version": 1,
  "server": {"name": "lablsp", "version": "0.1.0"},
  "spec": "3.17"
}
```

The real file is indented one value per line. It is shortened here.

## Members

| Member | Meaning |
| --- | --- |
| `schema_version` | Always `1`. lspdev refuses to read any other version. |
| `spec` | The LSP version the server was initialized as, such as `3.17`. |
| `client` | The [client profile](../guides/client-profiles.md) whose capabilities lspdev sent. |
| `server` | `serverInfo` from the initialize result: `name`, and `version` when the server sent one. Left out when the server sent no `serverInfo`. |
| `position_encoding` | The encoding the server chose, or `utf-16` when it chose none. |
| `capabilities` | The `capabilities` object from the initialize result, as the server sent it, apart from ordering. |
| `registrations` | Every `client/registerCapability` registration still in force when the server went quiet: its `method` and its `registerOptions` as `options`. |
| `incomplete` | `true` when the capture could not prove it saw every registration. |
| `incomplete_reasons` | Why, always a list: `registrations_unsettled` when the server was still sending messages at the settle timeout. |

## What makes it deterministic

- Every object's members are sorted by name, at every depth.
- Arrays whose order means nothing are sorted, and their duplicates
  dropped. Wherever they appear, these members are sets:
  `triggerCharacters`, `retriggerCharacters`, `moreTriggerCharacter`,
  `allCommitCharacters`, `commands`, `codeActionKinds`, `watchers`,
  `documentSelector`, and `filters`.
- Every other array keeps the server's order. A semantic token legend is
  the clearest case: a token's type is its index in `tokenTypes`, so
  reordering the legend changes what every token means.
- Registration ids are dropped. Servers make them up, often at random,
  and a client never relies on them. Registrations are sorted by method,
  then by options.
- Nothing about the run is recorded: no timestamp, no duration, no host.
- The file is indented by two spaces and ends with a newline.

```mermaid
flowchart LR
  raw["initialize result<br/>and registrations"] --> sets["sort set arrays"]
  sets --> ids["drop registration ids"]
  ids --> keys["sort members"]
  keys --> file["snapshot file"]
```

## Writing safely

With `--out`, lspdev writes to a temporary file in the same directory
and renames it into place, so a reader never sees half a snapshot. An
incomplete capture never replaces a file that is already there.

## Reading

`lspdev diff` refuses a file that is not a snapshot, has no
`schema_version`, has a `schema_version` other than `1`, or whose
`incomplete` and `incomplete_reasons` disagree. These are usage errors,
exit class 2.
