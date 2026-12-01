---
description: "List the code actions a language server offers at a range, and apply one in memory with a unified diff."
---

# lspdev actions

```text
lspdev actions [flags] LOCATION [-- server argv...]
```

`actions` opens the file, waits briefly for its diagnostics, and sends
`textDocument/codeAction` for the [location](request.md#locations), with
the diagnostics that overlap it as the context. It lists what the server
offers. With `--apply`, it applies one action the way an editor does and
can print what changed as a unified diff.

```bash
lspdev actions main.lab:2:13 -- ./bin/lablsp
lspdev actions main.lab:2:13 --apply 1 --diff -- ./bin/lablsp
lspdev actions main.go:10:1-14:2 --kind refactor.extract --apply 'Extract function' -- gopls serve
```

```text
1. Define z  (quickfix, preferred)
2. Define all undefined names  (source.fixAll, command lab.defineAll)

Applied 1. Define z

--- a/main.lab
+++ b/main.lab
@@ -1,2 +1,3 @@
+let z = 0
 let x = 1
 let y = x + z
```

## Applying an action

```mermaid
flowchart TD
  pick["--apply N or TITLE"] --> kind{Command or CodeAction?}
  kind -->|Command| exec["workspace/executeCommand"]
  kind -->|CodeAction| edit{Has an edit?}
  edit -->|"no, but has data and the server resolves"| resolve["codeAction/resolve"]
  resolve --> apply
  edit -->|yes| apply["apply the WorkspaceEdit in memory"]
  apply --> cmd{Has a command?}
  edit -->|"no, and nothing to resolve"| cmd
  cmd -->|yes| exec
  cmd -->|no| done[print the result]
  exec --> done
```

The edit lands in lspdev's in-memory copy of the workspace, never on disk.
A command the server runs can send `workspace/applyEdit` back, and lspdev
applies that edit to the same copy, so `--diff` shows both. An edit that
does not apply, for example because it names a stale document version,
fails the command with class 20.

## Flags

`--apply N|TITLE`
:   Apply the action with this 1-based index, or with exactly this title.
    An unknown title is a usage error that lists the titles on offer.

`--diff`
:   With `--apply`, print a unified diff of every file the action changed.

`--kind KIND`
:   Only ask for this code action kind, such as `quickfix`. Repeatable.

`--quiet DURATION`
:   How long diagnostics must stay unchanged before asking. Default
    `250ms`. A server that publishes nothing is asked anyway after a
    couple of seconds.

`--language ID`
:   The `languageId` for the file. The default is the file extension.

The [server flags](index.md#server-flags) choose the server.

## JSON

```json
{"ok":true,"command":"actions","result":{"applied":{"edit":{"edit":{"documentChanges":[...]},"result":{"changed":["file:///work/main.lab"],"annotations":[],"needsConfirmation":false},"label":"Define z","applied":true},"title":"Define z","changes":[{"path":"main.lab","uri":"file:///work/main.lab","diff":"--- a/main.lab\n+++ b/main.lab\n@@ -1,2 +1,3 @@\n+let z = 0\n let x = 1\n let y = x + z\n"}],"index":1,"resolved":true},"actions":[{"title":"Define z","kind":"quickfix","index":1,"preferred":true,"hasEdit":false},{"title":"Define all undefined names","kind":"source.fixAll","command":"lab.defineAll","index":2,"hasEdit":false}]}}
```

`resolved` is true when lspdev had to call `codeAction/resolve` to get the
edit. `hasEdit` says whether the action carried its edit in the list.

## Exit classes

| Code | When |
| --- | --- |
| 0 | The actions were listed, and the chosen one applied |
| 2 | A bad location, `--diff` without `--apply`, an index or title that matches nothing, or a disabled action |
| 10 | The server could not be started or the connection dropped |
| 20 | The server answered with an error, or its edit does not apply |
| 60 | The command timed out |
