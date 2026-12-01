---
description: "Capture an LSP session with lspdev proxy, turn it into a scenario suite with record convert, or replay it against a new server build and see which answers changed."
---

# Record, replay, and turn sessions into scenarios

A recording is a session you already had: the documents your editor
opened, the requests it made, and what the server answered, in order.
[`lspdev proxy`](proxy.md) writes one while you work. Once you have it,
lspdev can do two things with it.

- **Convert it into a suite.** `lspdev record convert` writes a
  [scenario suite](../reference/scenario-format.md) that sends the same
  messages and checks the server still gives the same answers. You run
  it with `lspdev test`, edit it, and keep it in the repository.
- **Replay it.** `lspdev replay` sends the same messages to a server
  right now and lists every answer that changed. Nothing is written, so
  it is the quick question: did this build change anything my editor
  would see?

```mermaid
flowchart LR
  editor["editor"] --> proxy["lspdev proxy --record"]
  proxy --> rec[("session.jsonl")]
  rec --> convert["lspdev record convert"]
  convert --> suite["suite.yaml + workspace/"]
  suite --> test["lspdev test"]
  rec --> replay["lspdev replay"]
  replay --> report["differences, exit 30"]
```

## Capture a session

Put the proxy in front of the server in your editor's settings, as the
[proxy guide](proxy.md) shows, and add `--record`:

```bash
lspdev proxy --record session.jsonl -- ./bin/my-server --stdio
```

Do what you want to keep, then close the editor. The recording is in
the [recording format](../reference/recording-format.md). Add
`--redact` when the source must not leave your machine. Every position
in a redacted recording stays valid, so it converts and replays the
same way, but the text the server answers with is masked too, and a
server that reads it may answer differently.

## Turn it into a suite

```bash
lspdev record convert --out tests/lsp/session session.jsonl -- ./bin/my-server --stdio
lspdev test tests/lsp/session/suite.yaml
```

`--out` gets the suite and a `workspace/` directory beside it:

- Every document the editor opened under the workspace root becomes a
  file in `workspace/`, with the text it had when it was first opened.
- Every message the editor sent becomes a step that sends it as
  recorded: a `notify` step for a notification and a `request` step
  for a request.
- Every answer becomes the request step's assertion: `equals` with the
  recorded result, or `expect_error` with the recorded error code.

The recorded workspace root is replaced by `${root_uri}` wherever it
appears, in params and in answers alike, so the suite runs in the
fresh workspace `lspdev test` makes for each case. A literal `${` in
recorded text is written as `$${`, so it is never read as a variable.

```yaml
- request:
    method: textDocument/completion
    params:
      position: {character: 1, line: 2}
      textDocument: {uri: "${root_uri}/main.lab"}
  assert:
    - equals:
        isIncomplete: false
        items:
          - {kind: 14, label: let}
          - {kind: 6, label: x, data: {name: x, uri: "${root_uri}/main.lab"}}
      ignore:
        - $.items[*].data
```

### What changes between runs

Some values are a server's own business and change from one run to the
next without the answer meaning anything else: the `data` a server
attaches to a completion item, code action, code lens, or inlay hint so
it can resolve it later, and the `resultId` of pulled diagnostics and
semantic tokens. The converter adds an `ignore` for each of these
paths that the recorded answer has, and nothing else. When your server
has its own volatile fields, such as a timestamp in hover text, add
them to `ignore` by hand.

### What the suite leaves out

The runner owns some of the session, so these messages get no step,
and `record convert` lists each one it skipped:

- `initialize`, `initialized`, `shutdown`, and `exit`. The runner sends
  them around every case, with the capabilities of the suite's
  `client_profiles` entry. Set `--client` to the profile closest to the
  editor you recorded, because a server may answer a Markdown client
  differently from a plain-text one.
- `$/cancelRequest`, and any request the server never answered.
- The editor's answers to the server's own requests, such as
  `workspace/configuration`. The runner answers those itself, from the
  suite's `settings`.

Messages the server pushes, such as `publishDiagnostics`, are not
asserted. Add a [`diagnostics` step](../reference/scenario-steps.md#documents)
where you care about them.

## Replay it

```bash
lspdev replay session.jsonl -- ./bin/my-server --stdio
```

Replay sends the editor's messages in their recorded order, its
`initialize` included, with fresh request ids. When the server asks
the client something, replay gives the editor's recorded answer to
the same method. Each answer is compared with the recorded one by
value: member order never matters, and the volatile paths above are
left out.

```text
sent 17 messages, compared 12 answers: 4 differences
  message 5 textDocument/hover /range/end/character: recorded 9, live 1
  message 5 textDocument/hover /range/start/character: recorded 8, live 0
  ...
```

Each difference names the request's position in the recording, the
method, and a JSON pointer into the answer. A request that failed where
it used to succeed, or the other way round, or with another error code,
is a difference at `/error`. Any difference exits with class 30, so
replay works as a CI gate against a recording you trust.

When the workspace has moved, `--root DIR` sends that directory in place
of the recorded root, in every message and in every expected answer.
`--ignore` leaves out more paths, as `ignore` does in a suite.

## Choosing between them

Replay needs nothing but the recording, and answers at once. Use it
while you change a server, to see what moved. Convert when an answer is
worth keeping as a test: the suite is a file you review, trim to the
steps that matter, and run in CI next to the suites you wrote by hand.
