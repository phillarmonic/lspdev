---
description: "The lspdev scenario suite format, schema version 1: targets, spec and client matrices, workspaces, markers, settings, variables, secrets, cases, steps, positions, captures, and assertions, with the published JSON Schema."
---

# Scenario format

A scenario suite is one YAML or JSON file. It names a server, describes the
workspace the server sees, and lists cases. Each case starts a fresh server
session and runs its steps in order: open a document, ask for a hover,
read diagnostics, apply a quick fix, and assert on what came back.

```yaml
schema_version: 1
name: lab basics
target:
  command: [lablsp]
workspace:
  files:
    main.lab: |
      let {|x_def}x = 1
      let y = {|x_use}x + {[undef}z{undef]}
cases:
  - name: hover shows the definition
    steps:
      - hover: {doc: main.lab, at: x_use}
        assert:
          - text: {contains: "let x = 1"}
  - name: z is undefined
    steps:
      - diagnostics: {doc: main.lab}
        assert:
          - diagnostics:
              exact: true
              items:
                - {range: undef, severity: error, code: undefined}
```

A suite is a document, not a script. It has no loops, no conditionals, and
no shell. lspdev reads the whole file before it starts anything, and an
invalid suite never runs.

## Loading and errors

lspdev reads JSON when the file starts with `{` or `[`, and YAML otherwise.
Loading is strict:

- An unknown key is an error, with the nearest known key suggested, so a
  typo such as `hovr` cannot silently skip a check.
- Keys that ask for a shell, such as `shell`, `bash`, `script`, `exec`, or
  `run`, are rejected with a reason. `target.command` must be an argv
  array. A string is refused, because lspdev never runs a shell line.
- Duplicate keys are errors in both YAML and JSON.
- Values must have the right type. YAML timestamps and binary values must
  be quoted.

lspdev reports every problem it finds in one error, each at a JSON pointer
into the document, and exits with class 2:

```text
suite.yaml: 3 problems
  /cases/0/steps/0/hovr: unknown field; did you mean "hover"?
  /cases/1/steps/2/hover/at: main.lab: no marker named "x_us"
  /target/command: must be an argv array, not a shell string
```

```mermaid
flowchart LR
  file[suite file] --> parse[parse YAML or JSON]
  parse --> walk[keys and types]
  walk -->|problems| err[exit 2 with every problem]
  walk --> check[names, references, markers]
  check -->|problems| err
  check --> run[run the cases]
```

The checks after the walk need the whole document. They include durations,
names, `${...}` references, and every marker and text anchor a step uses.
lspdev resolves markers against the documents, following `change` steps in
order, so a reference to a marker that a change removed fails at load time,
not halfway through a run.

## The JSON Schema

lspdev publishes the format as a JSON Schema, draft 2020-12, at
[`schemas/suite.v1.json`](../schemas/suite.v1.json). Point your editor at
it for completion and checking as you type:

```yaml
# yaml-language-server: $schema=https://phillarmonic.github.io/lspdev/schemas/suite.v1.json
schema_version: 1
```

The schema rejects everything the key-and-type walk rejects. It cannot see
markers inside your documents, so `lspdev test` remains the final word.
lspdev's own tests check that the schema accepts every example suite in the
repository and rejects every invalid one.

## Top-level keys

| Key | Type | Meaning |
| --- | --- | --- |
| `schema_version` | integer | Required. Always `1` |
| `name` | string | Required. Names the suite in reports |
| `description` | string | Free text |
| `target` | object | Required. The server, see [Target](#target) |
| `spec` | version or list | LSP versions to run against. Default `3.17` |
| `client_profiles` | list | Client capability profiles to run as. Default `vscode` |
| `workspace` | object | The project the server sees, see [Workspace](#workspace) |
| `markers` | object | Marker delimiters, see [Markers](#markers) |
| `settings` | object | Answers to `workspace/configuration` |
| `init_options` | any | Sent as `initializationOptions` |
| `variables` | map | Literal strings, used as `${name}` |
| `secrets` | map | Values read from the environment, used as `${secrets.name}` |
| `defaults` | object | `timeout` for a case, `settle` for pushed diagnostics |
| `conformance` | object | `fail_on` and `allow` for the rules that observe every run |
| `budgets` | map | Performance limits for [`lspdev bench`](cli/bench.md#budgets); `lspdev test` ignores them |
| `cases` | list | Required. At least one [case](#cases) |

## Target

A target names exactly one server.

```yaml
target:
  profile: gopls            # a profile from lspdev.toml
```

```yaml
target:
  command: [pog, --lsp]     # an argv lspdev starts and talks to over stdio
  cwd: ../server
  env:
    POG_LOG: debug
```

```yaml
target:
  tcp: 127.0.0.1:9257       # a server that is already listening
```

`cwd` and `env` only apply to `command`. The server starts in the suite
file's directory, so a relative path in `command` is relative to the
suite, and a relative `cwd` is relative to the same place. `cwd` may
use `${...}` references (see [Variables and
secrets](#variables-and-secrets)), so `cwd: ${root_path}` starts the
server in the case's own workspace copy. A [profile](config.md) carries
its own command, transport, and settings.

## Matrices

`spec` and `client_profiles` turn a suite into a matrix. Every case runs
once per pair:

```yaml
spec: [3.17, "3.18"]        # or "all"
client_profiles: [minimal, vscode, neovim]   # or [all]
```

YAML reads an unquoted `3.17` as a number. lspdev reads that number as the
version, so quoting it is optional. The profiles are the
[built-in client profiles](../guides/client-profiles.md): `minimal`,
`maximal`, `vscode`, `neovim`, `zed`, `lsp4ij`, and `helix`.

## Workspace

The workspace is the directory lspdev creates for each case and sends as
the root. It can come from a directory, from inline files, or both. Inline
files are laid over the directory.

```yaml
workspace:
  dir: fixtures/project     # relative to the suite file, copied for each case
  files:
    src/main.lab: |
      let {|x}x = 1
```

Paths use `/` and must stay inside the workspace. A step names a document
by the same path, in `doc`. A document a step uses must be in `files` or
under `dir`.

## Markers

Markers name places in a document without counting columns. lspdev strips
them before the server sees the text, so the server never knows they were
there.

| Marker | Names |
| --- | --- |
| `{|name}` | A position |
| `{[name}` ... `{name]}` | A range |

If your language uses `{` itself, pick other delimiters:

```yaml
markers:
  open: "<<"
  close: ">>"
```

Then the markers read `<<|name>>`, `<<[name>>`, and `<<name]>>`. Set both
delimiters or neither. A marker problem in an inline file, such as a
duplicate name or an unclosed range, is reported at load time.

## Positions and ranges

Wherever a step takes a position (`at`), it accepts three forms:

```yaml
at: cursor                       # the {|cursor} marker
at: {marker: cursor}             # the same, spelt out
at: {line: 2, character: 4}      # zero-based, in UTF-16 code units
at: {line: 2, character: 4, encoding: utf-8}
at: {find: "x +", occurrence: 2, offset: 1}
```

An explicit position is counted in the `encoding` it names, `utf-16` by
default, whatever encoding the server negotiates. lspdev converts it, and
rejects a position past the end of a line or inside a character rather
than clamping it. A text anchor finds the `occurrence`-th match of `find`,
the first by default, then moves `offset` characters from its start. A
negative offset moves left. [Positions](../guides/positions.md) has the
details.

A range (`range`) has three forms too:

```yaml
range: undef                     # the {[undef} ... {undef]} markers
range: {start: a, end: {line: 0, character: 9}}
range: {find: "x + z"}           # the span of the match
```

A position marker used as a range gives an empty range there, which is
what a code action at the cursor wants. A range marker used as a position
gives the start of the range. A `range` assertion that compares such an
empty range fails with a hint naming the position marker, because the span
is usually what was meant.

## Variables and secrets

```yaml
variables:
  greeting: hello
secrets:
  token:
    from_env: LAB_TOKEN
```

Strings in the target, `settings`, `init_options`, raw request params,
command arguments, and assertion values can use `${greeting}`,
`${secrets.token}`, and two built-ins: `${root_uri}`, the workspace root as
a `file://` URI, and `${root_path}`, the same as a local path. Inside a
case they can also use values that earlier steps [captured](#captures).
Write `$${` for a literal `${`.

Variables are literal: a variable cannot refer to another variable or a
secret. A secret's value is read from the environment when the suite runs.
It never appears in the suite file and is redacted from reports.

## Conformance

The conformance engine observes every message of every case. A rule broken
at or above `fail_on` fails the case with class 20, even when every
assertion passed.

```yaml
conformance:
  fail_on: warning          # error (default), warning, info, or never
  allow: [LSP-SEM-002]      # report these rules as suppressed
```

[Conformance rules](conformance-rules.md) lists the rule IDs.

## Cases

```yaml
cases:
  - name: hover shows the definition
    timeout: 30s
    steps: [...]
  - name: inlay hints
    skip: the server has no inlay hints yet
    steps: [...]
```

| Key | Meaning |
| --- | --- |
| `name` | Required and unique. Names the case in reports |
| `timeout` | Bounds the whole case. Defaults to `defaults.timeout` |
| `skip` | When set, the case is reported as skipped, with this reason |
| `steps` | Required. At least one step |

Each case starts its own server session: initialize, the steps, then
shutdown and exit. One case cannot leak state into the next.

## Steps

A step runs exactly one operation, named by its key, then checks the
result:

```yaml
- id: hover_x                    # optional, unique in the case
  hover: {doc: main.lab, at: x_use}
  capture:
    - {name: hover_text, path: $.contents.value}
  assert:
    - text: {contains: "let x"}
```

| Operation | Sends | Fields |
| --- | --- | --- |
| `open` | `didOpen` | `doc`, `language_id` (default: the file extension) |
| `change` | `didChange` | `doc`, and `text` (the whole new text) or `edits` (`range`, `text`) |
| `save`, `close` | `didSave`, `didClose` | `doc` |
| `hover`, `signature_help`, `definition`, `declaration`, `type_definition`, `implementation`, `document_highlight`, `prepare_rename` | the request of that name | `doc`, `at` |
| `completion` | `completion` | `doc`, `at`, `trigger_character`, `resolve` |
| `references` | `references` | `doc`, `at`, `include_declaration` (default true) |
| `rename` | `rename` | `doc`, `at`, `new_name`, `apply` |
| `document_symbol`, `folding_range`, `semantic_tokens`, `document_link`, `code_lens` | the request of that name | `doc` |
| `inlay_hint` | `inlayHint` | `doc`, `range` (default: the whole document) |
| `formatting` | `formatting`, or `rangeFormatting` with `range` | `doc`, `range`, `options` (`tab_size`, `insert_spaces`) |
| `code_action` | `codeAction` | `doc`, `range`, `only`, `select`, `resolve`, `apply` |
| `workspace_symbol` | `workspace/symbol` | `query` |
| `execute_command` | `workspace/executeCommand` | `command`, `arguments` |
| `diagnostics` | waits for pushed diagnostics, or pulls them | `doc`, `mode` (`push` or `pull`), `settle` |
| `request`, `notify` | any method | `method`, `params` |

A request on a document that is not open yet opens it first, so `open` is
only needed to set a `language_id`. Markers in a `change` step's new
`text` are parsed like the workspace's, and later steps use the new ones.

`code_action` sends the document's current diagnostics that overlap the
range. `select` picks one action by `title`, `kind`, `code` (a
diagnostic code the action fixes), and `preferred`. `resolve` sends
`codeAction/resolve` for it, and `apply` applies its edit to the
workspace and runs its command. `resolve` and `apply` need `select`.
`rename` with `apply` applies the rename's edit the same way.
[Autofixes](../guides/autofixes.md) walks through both.

`request` and `notify` send any method with `params` as written. They
cannot send `initialize`, `initialized`, `shutdown`, or `exit`, which the
runner sends around every case.

[Scenario steps](scenario-steps.md) describes what each operation does at
run time.

### Expected errors

```yaml
- request: {method: lab/unknown}
  expect_error: {code: -32601, message: "not found"}
```

With `expect_error`, the step passes only when the server answers with a
JSON-RPC error. `code` and `message` (a substring) narrow which one.

### Captures

```yaml
capture:
  - {name: first_label, path: "$[0].label"}
```

A capture binds the value at a JSON path in the step's result to a name
that later steps of the same case use as `${first_label}`. A capture
cannot reuse a variable, secret, built-in, or earlier capture name, and a
step's own assertions cannot use its captures.

## Assertions

Each assertion holds exactly one matcher. The generic matchers look at the
value at `path`, a JSON path starting with `$` that defaults to the whole
result:

| Matcher | Passes when the value |
| --- | --- |
| `equals` | is equal to this JSON value, including `null` |
| `subset` | contains this object or array: every member or element given is present |
| `contains` | is a string containing this string, or an array containing this element |
| `matches` | is a string matching this regular expression |
| `exists` | is present (`true`) or absent (`false`) |
| `count` | is an array or object of this size, or a wildcard path matches this many values |
| `golden` | equals the JSON in this file, relative to the suite |
| `schema` | validates against this JSON Schema, inline or in a file |
| `range` | is a range equal to this marker or anchor; `path` defaults to `$.range` |

`equals` and `golden` also take `ignore`, a list of JSON paths left out
of both sides, such as `["$[*].detail"]` for a field that changes between
builds.

Two matchers look at the step itself rather than its result:

| Matcher | Passes when |
| --- | --- |
| `latency` | the step took no longer than this duration, such as `200ms` |
| `no_violations` | the step's messages broke no conformance rule; it must be `true` |

The LSP-aware matchers understand the result they are given and take no
`path`:

```yaml
assert:
  - text: {contains: "func Add"}          # hover or signature text; or equals, matches, golden
  - labels:                               # completion, symbols, code actions, lenses
      include: [x, y]
      exclude: [z]
      order: [x, y]                       # x is listed before y
      kinds: {x: variable}
  - locations:                            # navigation results
      - {doc: main.lab, range: def}
  - symbols:                              # document symbols, as a tree
      - {name: x, kind: variable, range: def}
  - diagnostics:
      exact: true                         # no diagnostics besides these
      items:
        - {range: undef, severity: error, code: undefined, message: z}
        - at: undef
          message_matches: "^z "
          tags: [unnecessary]
          related: [{doc: main.lab, range: def}]
  - files:                                # documents after an applied edit
      main.lab: golden/main.lab.fixed
  - after: golden/fixed                   # the whole workspace after it
```

A diagnostic item matches on every field it sets. `message` is a
substring, `code` is compared as text, and `at` matches any diagnostic
whose range covers that position. Severities, tags, and kinds are the
metaModel's names in lower case, and the loader rejects any other.
`diagnostics: {exact: true}` with no items asserts there are none. A path
that does not exist at run time fails the assertion: it never counts as a
pass.

[Assertions](assertions.md) describes how each matcher compares.

## Examples

`testdata/scenarios/valid` in the repository holds a suite that uses every
part of this format, a JSON suite over a workspace directory, and a
minimal one. `testdata/scenarios/invalid` holds a suite for each kind of
mistake the loader catches, with the problems it reports.
