---
description: "List conformance rules."
---

# lspdev rules

```text
lspdev rules [--spec 3.17|3.18|all]
```

`rules` prints every [conformance rule](../conformance-rules.md) that runs
against an LSP version, with its severity, the versions it applies to, the
spec section it cites, and the requirement IDs behind it. It talks to no
server.

```bash
lspdev rules
lspdev rules --spec 3.18
lspdev --format json rules --spec all
```

```text
LSP-LIFE-001  error    3.17 3.18  No requests after shutdown
  https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#shutdown
  3.17/shutdown/MUST_NOT-001
```

When no rule applies, it prints `no conformance rules for LSP 3.17`.

## Flags

`--spec VERSION`
:   `3.17` (the default), `3.18`, or `all`. A version lists only the rules
    that run against it, with citations and requirement IDs for that
    version. `all` lists every rule, citing the newest version each one
    applies to.

## JSON

```json
{"ok":true,"command":"rules","result":{"spec":"3.17","rules":[{"id":"LSP-LIFE-001","title":"No requests after shutdown","severity":"error","versions":["3.17","3.18"],"section":"shutdown","citation":"https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#shutdown","requirements":["3.17/shutdown/MUST_NOT-001"]}]}}
```

## Exit classes

| Code | When |
| --- | --- |
| 0 | The list was printed, even when it is empty |
| 2 | An unknown `--spec`, or an argument |
