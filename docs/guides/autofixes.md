---
description: "Apply a server's code actions and renames to an in-memory workspace, compare the result with golden after-files, and assert on the raw edit."
---

# Test code actions and autofixes

A quick fix is only as good as the text it leaves behind. lspdev tests
one the way an editor uses it: it asks for the code actions, picks one,
applies its edit to the case's workspace, and compares every file with a
golden copy of how the workspace should look afterwards. The edit itself
is still the step's result, so you can assert on its JSON as well.

```mermaid
flowchart LR
  ask["codeAction"] --> pick["select one action"]
  pick --> lazy{"edit left out?"}
  lazy -->|yes| resolve["codeAction/resolve"]
  lazy -->|no| apply
  resolve --> apply["apply the WorkspaceEdit"]
  apply --> cmd["run its command:<br/>workspace/applyEdit"]
  cmd --> change["didChange for open documents"]
  change --> golden["after: compare with<br/>the golden tree"]
```

## A first fix

Say your server reports an undefined name and offers to define it. The
case waits for the diagnostic, applies the fix for it, and checks the
whole workspace:

```yaml title="suites/quickfix.yaml"
schema_version: 1
name: quick fix
target:
  command: [../bin/my-server, --stdio]
workspace:
  files:
    main.lab: |
      let y = {[z}z{z]} + 1
    other.lab: |
      let w = 2
cases:
  - name: define an undefined name
    steps:
      - diagnostics: {doc: main.lab}
        assert:
          - diagnostics:
              items: [{range: z, code: undefined}]
      - code_action:
          doc: main.lab
          range: z
          select: {code: undefined}
          apply: true
        assert:
          - equals: "Define z"
            path: $.title
          - after: golden/define-z
      - diagnostics: {doc: main.lab}
        assert:
          - diagnostics: {exact: true}
```

`select` names the action to apply. Here it is the one that fixes a
diagnostic with code `undefined`. It can also match on `title`, on
`kind` (which matches sub-kinds too, so `quickfix` picks
`quickfix.import`), and on `preferred`. Every field you set has to
match.

The last step checks the server agrees the fix worked: the edit reached
it as a `didChange`, so its diagnostics come from the fixed text.

## Golden after-files

`after` names a directory, next to the suite, holding every file the
workspace should have after the step. The first time, there is nothing
to compare with, so the run fails and tells you to create it:

```bash
lspdev test --update suites/quickfix.yaml
git diff suites/golden/
```

```text
suites/golden/define-z/
├── main.lab        let z = 0 / let y = z + 1
└── other.lab       unchanged, and checked too
```

Review the files before you commit them: they are the behaviour you are
locking in. From then on, any difference fails with a unified diff per
file:

```text
FAIL  define an undefined name [vscode@3.17] 231ms
      step 2 (code_action)
        after: the workspace differs from golden directory golden/define-z: main.lab (modified)
          --- golden/main.lab
          +++ workspace/main.lab
          @@ -1,2 +1,2 @@
          -let z = 1
          +let z = 0
           let y = z + 1
```

Because the directory holds the whole workspace, a fix that touches a
file it should not have fails too, and so does one that creates a stray
file (`extra`) or deletes one the golden tree still has (`missing`). When
you only care about one document, `files` compares just that one:

```yaml
          - files: {main.lab: golden/define-z/main.lab}
```

`--update` rewrites the directory to match the workspace exactly,
removing files it no longer has. It never touches a golden tree that
already matches.

## Lazy edits and commands

Many servers leave the edit out of the action list and fill it in when
the editor asks with `codeAction/resolve`. With `apply`, lspdev resolves
an action that has no edit, when the server resolves actions, so the
suite does not need to know which way the server works. Whether a server
resolves lazily often depends on the client: run the suite under several
[client profiles](client-profiles.md) to cover both.

Some actions carry a command instead of an edit, and the server makes its
change with `workspace/applyEdit` while the command runs. `apply` runs
the command, and lspdev applies each edit the server sends, so the
golden tree sees the result either way:

```yaml
      - code_action:
          doc: main.lab
          range: all
          only: [source.fixAll]
          select: {kind: source.fixAll}
          apply: true
        assert:
          - after: golden/fix-all
```

## Renames and new files

`rename` takes `apply` too. A rename that reaches files no step opened
is applied to them as well, since lspdev gives its in-memory workspace
every file of the case's workspace up front:

```yaml
      - rename: {doc: main.lab, at: count, new_name: total, apply: true}
        assert:
          - after: golden/rename-total
```

Edits with resource operations, which create, rename, or delete files,
are applied in order, and the golden tree shows the files that result.
A refactoring that moves code to a new file passes when the new file is
in the golden directory with the right content and the old file lost
what moved.

## Assert on the edit itself

The step's result is the action as lspdev applied it, resolved when it
was resolved. Every [assertion](../reference/assertions.md) works on it,
which is useful for what the files cannot show, such as the edit's
shape or its annotations:

```yaml
        assert:
          - subset:
              edit:
                documentChanges: [{kind: create}]
          - golden: golden/extract.action.json
```

## Broken edits

The specification says a server must never send overlapping edits, and
must name the document version an edit was computed for. lspdev does
not guess what an editor would do with such an edit: it refuses to apply
it and fails the step, naming the conformance rule the edit breaks. The
golden comparison never runs, so a broken edit cannot pass as a merely
different result:

```text
FAIL  apply an overlapping fix [vscode@3.17] 17ms
      step 1 (code_action): the server's edit breaks LSP-SEM-004, so it was not applied: ... edits 0 (0:0-0:3) and 1 (0:2-0:5) overlap
      conformance error LSP-SEM-004 textDocument/codeAction: edit 1 (0:2-0:5) overlaps edit 0 (0:0-0:3)
        https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#textEditArray
```

The conformance report cites the spec section, so the failure tells the
server's author what to fix.

## Next

- [Scenario steps](../reference/scenario-steps.md#code_action) lists
  every `code_action` field.
- [Assertions](../reference/assertions.md#after) explains `after` and
  `files`.
- [Conformance rules](../reference/conformance-rules.md) lists LSP-SEM-004
  and LSP-SEM-005.
