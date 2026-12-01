---
description: "How lspdev is built and how to contribute to it."
---

# Contributing

- [Architecture](architecture.md): package layout and design rules.
- [Protocol code generation](codegen.md): how the LSP types are generated
  from the metaModel and how to regenerate them.
- [The lab language server](lab-server.md): the fault-injectable server
  lspdev tests itself against.
- [The client session](client-session.md): the lifecycle state machine
  and the server-to-client requests lspdev answers.

Run `xdrun ci` before sending a change. It runs vet, formatting and modernizer
checks, lint, tests, the build, security scanners, and the strict docs build.
