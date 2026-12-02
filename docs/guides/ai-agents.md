---
description: "Give an agent stable JSON output and exit classes so it can verify language server changes."
---

# Use lspdev with AI coding agents

A coding agent that edits a language server needs a check it can run after
every change and read without guessing. lspdev is built for that: one command
is one connection, results go to stdout, logs go to stderr, and every outcome
is an [exit class](../reference/cli/index.md#exit-classes) rather than a
sentence to interpret.

## The loop

Give the agent three commands, in this order, and tell it to branch on the
exit code:

```bash
go build -o bin/my-server ./cmd/my-server
lspdev --format json check --workspace testdata/examples -- ./bin/my-server
lspdev --format json test suites/ -- ./bin/my-server
```

| Exit | What the agent should do |
| --- | --- |
| 0 | Nothing to fix |
| 2 | Fix the lspdev command or `lspdev.toml`, not the server |
| 10 | The server did not start: read stderr, then fix the build or the argv |
| 20 | Read `result` for the rule ID and JSON pointer, then fix the server |
| 30 | A scenario expectation failed; decide whether the server or the suite is wrong |
| 40 | The interface changed; confirm it was intended before updating the snapshot |
| 60 | Indeterminate; rerun with a longer `--timeout` before changing code |

Exit 60 is the one agents get wrong. It means lspdev could not decide, not
that the server is broken, so an agent should never "fix" code because of it.

## Reading the JSON

`--format json` prints one envelope per command on a single line, with keys in
a fixed order, so the same input produces the same bytes:

```json
{"ok":false,"command":"check","error":"3 conformance violation(s) at error or above","class":"protocol","exit_code":20,"result":{"workspace":"testdata/check/lab","failOn":"error","cells":[...]}}
```

`ok`, `command`, `error`, `class`, and `exit_code` are the same fields
[mcpdev](https://github.com/phillarmonic/mcpdev) prints, so an agent that
already drives mcpdev reads lspdev without new instructions. Each violation
inside `result` carries the rule ID, the frame number, the method, a JSON
pointer, and the spec link: enough to find the line of server code that
produced it.

## Keep the agent honest

- **Lock behaviour before refactoring.** Ask the agent to run
  `lspdev snapshot` and a scenario suite before it starts, then `lspdev diff`
  and the suite after. A refactor that changes the interface exits 40.
- **Do not let it allow rules away.** `--allow` exists for decisions a person
  made. An agent that adds `--allow` to make a check pass has hidden the bug.
- **Prefer `check` for unknown changes.** It needs no tests, so it catches
  regressions in features nobody wrote a scenario for.

## Install the skill

The same guidance ships as an agent skill, so a repository that tests an LSP
server can install it instead of retyping a block. The skill lives in
[phillarmonic/ai-skills](https://github.com/phillarmonic/ai-skills/tree/master/skills/lspdev)
and [Repertoire](https://phillarmonic.github.io/repertoire-ai/) installs it
into every agent you use and pins it with a lockfile you commit:

```bash
repertoire add lspdev --catalog phillarmonic
```

The skill carries what this page summarizes: target selection, the JSON
envelope, and every exit class. It adds the scenario format and markers, the
conformance rule families and SARIF output, troubleshooting for the common
failures, and copyable assets: `lspdev.toml` profiles (including drun and POG
examples), smoke, hover, diagnostics, and autofix suites with golden files, and
a GitHub Actions workflow that writes SARIF. It also installs an `AGENTS.md`
pointer that tells an agent to reach for `lspdev` instead of hand-rolling a
protocol client.

## Put it in the instructions

A short block in the repository's `AGENTS.md` is enough:

```markdown
## Verify language server changes

After changing the server, build it and run:

    lspdev --format json check --workspace testdata/examples -- ./bin/my-server
    lspdev --format json test suites/ -- ./bin/my-server

Branch on the exit code. 20 and 30 are bugs to fix; 60 means rerun, not fix.
Never add `--allow` to make a check pass.
```
