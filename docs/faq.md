---
description: "Answers to common questions about lspdev: which servers it works with, how strict it is, false positives, safety, and what it does not do."
---

# FAQ

## Does it work with my server's language?

Yes. lspdev speaks the protocol, not the language. It has been run against
gopls, typescript-language-server, the drun language server, and the POG
language server. Any server that speaks LSP over stdio or TCP works.

## Do I have to write tests before it finds anything?

No. `lspdev check` reads the capabilities your server advertises and probes
each one on a workspace you point it at. Scenario suites come later, when you
want to lock specific answers. Start with
[the first check tutorial](tutorials/first-check.md).

## Which LSP versions does it support?

3.17, the default, and 3.18, chosen with `--spec 3.18` or `--spec all`. Both
are generated from the official metaModel. See
[compatibility](reference/compatibility.md).

## How strict is it? Will it fail my build on day one?

Severity follows the spec's own wording: MUST is an error, SHOULD a warning,
MAY informational. By default only errors fail a run. Raise the bar with
`--fail-on warning`, or accept a specific rule with `--allow RULE-ID` when
you have decided to live with it.

## What if a rule is wrong?

Every violation links to the sentence of the spec it enforces, so you can
check the reasoning. If lspdev has misread the spec, that is a bug; report it
with the rule ID and the frame it fired on. In the meantime,
`--allow RULE-ID` or a [suppression rule](reference/conformance-rules.md#allow-lists-and-suppression)
keeps your build green.

## Is it safe to run on my workspace?

`check` never writes to disk: code actions are applied to an in-memory copy.
It does run the commands your server's code actions carry, through
`workspace/executeCommand`, and some servers write files when they do. Pass
`--no-commands` on a workspace you care about, or point `--workspace` at a
copy.

## Does it test editors or LSP clients?

No. lspdev plays the client and tests the server. The
[proxy](guides/proxy.md) still validates the messages a real editor sends,
for shape.

## Can I use it from Go tests?

Yes. The [`lspdevtest`](reference/lspdevtest.md) package runs suites and
checks from `go test`, against a binary or a Go server in process.

## How is it different from pytest-lsp?

pytest-lsp is a Python test framework; lspdev is a spec-driven harness with a
zero-authoring check and declarative suites. They work well together. See
[the comparison](compare.md).

## Is it fast enough for CI?

A full check of gopls on a three-file workspace sends 231 requests and
finishes in under three seconds on a laptop. Most of that time is the
server's own startup.

## How does it relate to mcpdev?

[mcpdev](https://github.com/phillarmonic/mcpdev) is the same kind of tool for
Model Context Protocol servers. The two share their output format and exit
classes, so a CI job or an agent that drives one can drive the other.
