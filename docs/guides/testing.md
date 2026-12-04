---
description: "Lock hover, completion, navigation, and diagnostics behaviour in YAML scenarios that run in CI."
---

# Write declarative language server tests

A scenario suite pins down what your server answers. It is one YAML
file with a workspace and a list of cases, and `lspdev test` runs it
against your server, under as many client profiles and LSP versions as
you ask for. This guide writes a suite for a small server, runs it, and
puts it in CI.

## A first suite

Say your server reports an error for a name that is used but never
defined. The suite gives it a document with one such name, waits for
the diagnostics, and checks them:

```yaml title="suites/diagnostics.yaml"
# yaml-language-server: $schema=https://phillarmonic.github.io/lspdev/schemas/suite.v1.json
schema_version: 1
name: diagnostics
target:
  command: [../bin/my-server, --stdio]
workspace:
  files:
    main.lab: |
      let x = 1
      let y = x + {[undef}z{undef]}
cases:
  - name: an undefined name is an error
    steps:
      - diagnostics: {doc: main.lab}
        assert:
          - diagnostics:
              exact: true
              items:
                - {range: undef, severity: error, message: z}
```

`{[undef}` and `{undef]}` are [markers](positions.md). They name the
range of `z` without counting columns, and lspdev strips them before the
server sees the file. The `diagnostics` step opens the document, since
no earlier step did, and waits until the server's diagnostics name the
document's current version and stop changing. With `exact: true`, any
other diagnostic fails the case.

Run it:

```console
$ lspdev test suites/diagnostics.yaml
diagnostics (suites/diagnostics.yaml)
  PASS  an undefined name is an error [vscode@3.17] 64ms

1 case: 1 passed
```

## Edit, then check again

A case is a sequence, so it can follow the document through edits. A
`change` with `edits` replaces ranges in order, and markers move with
the text around them:

```yaml
  - name: defining the name clears the error
    steps:
      - diagnostics: {doc: main.lab}
        assert:
          - count: 1
      - change:
          doc: main.lab
          edits:
            - {range: undef, text: "x"}
      - diagnostics: {doc: main.lab}
        assert:
          - diagnostics: {exact: true}
```

A `change` with `text` replaces the whole document instead. That text
can carry new markers, and later steps use them.

## Ask what an editor asks

Every LSP feature has a step of its own, which opens the document,
resolves your markers to positions, and checks the server offers the
method before it asks:

```yaml
  - name: hover and go to definition
    steps:
      - hover: {doc: main.lab, at: x_use}
        assert:
          - text: {contains: "let x = 1"}
      - definition: {doc: main.lab, at: x_use}
        assert:
          - locations: [{doc: main.lab, range: x_def}]
      - completion: {doc: main.lab, at: end, resolve: true}
        assert:
          - labels: {include: [x, y]}
```

[Scenario steps](../reference/scenario-steps.md) lists them all, from
`signature_help` to `code_action` with `select` and `resolve`.

## Any request

`request` sends any method with the params you write, for a method
without a step of its own, such as a server's own extension.
`${root_uri}` is the case's workspace root:

```yaml
      - open: {doc: main.lab}
      - request:
          method: textDocument/hover
          params:
            textDocument: {uri: "${root_uri}/main.lab"}
            position: {line: 1, character: 8}
        capture:
          - {name: hover_text, path: $.contents.value}
        assert:
          - text: {contains: "let x = 1"}
```

A capture keeps a value for later steps of the same case, as
`${hover_text}`. To check that a method fails the way it should, use
`expect_error`:

```yaml
      - request: {method: lab/unknown}
        expect_error: {code: -32601}
```

## Run as many clients as you support

Real editors send very different capabilities. `client_profiles` and
`spec` run every case once per pair:

```yaml
spec: [3.17, "3.18"]
client_profiles: [minimal, vscode, neovim]
```

or from the command line, for every suite at once:

```bash
lspdev test --client all --spec all suites/
```

A server that only works for the client its authors use fails here,
with the profile named in the report: `[minimal@3.18]`.

## Conformance comes free

Every message of every case goes through the
[conformance rules](../reference/conformance-rules.md). A violation at
or above `conformance.fail_on`, `error` by default, fails the case even
when its assertions pass, and the report cites the spec. While you fix
a violation you already know about, allow it so the rest of the suite
stays useful:

```yaml
conformance:
  allow: [LSP-SEM-001]
```

## Golden files

Some answers are too big to write by hand. A `golden` assertion keeps
the answer in a file next to the suite. The first run fails and says so,
and `--update` writes the file:

```bash
lspdev test --update suites/symbols.yaml
git diff suites/golden/
```

Golden JSON is written one way only, with sorted keys and two-space
indentation, so the file only changes in review when the answer did.
[Assertions](../reference/assertions.md#golden-files) has the details.

## In CI

`lspdev test` exits 0 when every case passes, 30 when an assertion
fails, and 20 when only conformance does. The
[exit classes](../reference/cli/test.md#exit-classes) list the rest.
`--junit` writes a report CI systems render as test results, while the
log keeps the readable text:

```yaml title=".github/workflows/lsp.yml"
- run: go build -o bin/my-server ./cmd/my-server
- run: lspdev test --junit lspdev.xml suites/ -- ./bin/my-server --stdio
- uses: actions/upload-artifact@v7
  if: always()
  with:
    name: lspdev-junit
    path: lspdev.xml
```

The server after `--` replaces every suite's own `target`, so the job
tests the binary it just built.

## Next

- [Scenario format](../reference/scenario-format.md) lists every key.
- [Scenario steps](../reference/scenario-steps.md) has one example per
  step.
- [Assertions](../reference/assertions.md) explains how each matcher
  compares.
- [lspdev test](../reference/cli/test.md) lists the flags and exit
  classes.
