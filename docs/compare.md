---
description: "lspdev compared with pytest-lsp, editor smoke testing, and a hand-rolled JSON-RPC client: what each does well and when to pick it."
---

# lspdev vs pytest-lsp, editor testing, and a hand-rolled client

Language server authors test in one of four ways. They are not exclusive, and
lspdev is not the right answer for every question. This page says what each
one is good at, as of November 2026.

## At a glance

| | lspdev | pytest-lsp | Editor smoke testing | Hand-rolled JSON-RPC client |
| --- | --- | --- | --- | --- |
| Checks every frame against the metaModel | Yes | Partly, through typed parsing | No | Only what you write |
| Cites the spec section for each violation | Yes | No | No | No |
| Finds bugs with no tests written | Yes, `check` | No | Partly, by hand | No |
| Plays several editors' client capabilities | Yes, seven built-in profiles | Yes, for some editors | One editor at a time | You configure them |
| Tests written in a general-purpose language | Go only, through `lspdevtest` | Yes, Python and pytest | No | Yes |
| Language-agnostic declarative suites | Yes, YAML | No | No | No |
| Records a real editor session and replays it | Yes, `proxy` and `replay` | No | No | No |
| Shows how the result renders in a real editor | No | No | Yes | No |

## pytest-lsp

[pytest-lsp](https://github.com/swyddfa/lsp-devtools) is a pytest plugin that
starts your server and gives each test an async client. It is a good fit when
your team already writes Python, when a test needs arbitrary logic between
requests, or when the server is built on pygls.

Pick lspdev instead when you want the spec to be the judge rather than your
own assertions, when the suite should be readable by people who do not write
Python, or when you want a conformance report before writing any test at all.
The two can run side by side in the same CI job.

## Editor smoke testing

Opening the server in VS Code or Neovim is the only way to see what users
see: how a hover renders, whether a completion menu feels right. No harness
replaces that.

It is a poor regression test. It is manual, it covers one editor's
capabilities per session, and an editor quietly tolerates many protocol
errors that another editor will not. `lspdev proxy` sits between the editor
and the server during that manual session and reports violations on stderr,
so the smoke test also becomes a conformance check. See
[Check a server while you use it](guides/proxy.md).

## A hand-rolled JSON-RPC client

Most servers start with a small test client written in the server's own
language. It is the cheapest thing to write and it can test anything.

It also checks only what its author thought to assert, it usually plays one
idealised client, and it has to learn framing, cancellation, progress, and
position encodings the hard way. lspdev's [wire layer](reference/wire.md)
records framing anomalies with byte offsets, and its positions are counted in
UTF-16 unless the two sides negotiate otherwise.

For a Go server, [`lspdevtest`](reference/lspdevtest.md) gives you the same
suites and checks from `go test`, in process, so you keep the convenience of
an in-language client.

## What lspdev does not replace

- **Unit tests of your analysis.** lspdev sees the protocol, not your type
  checker.
- **Client testing.** lspdev tests servers. It has no fake server for testing
  an editor extension.
- **Every requirement of the spec.** [Spec coverage](reference/spec-coverage.md)
  lists which requirements a rule enforces today.
