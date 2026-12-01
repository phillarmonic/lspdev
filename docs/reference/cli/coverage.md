---
description: "Report which LSP specification requirements a conformance rule enforces, per version and keyword level, and fail when coverage drops below a baseline."
---

# lspdev coverage

```text
lspdev coverage [--spec VERSION] [--level LEVEL] [--summary] [--baseline FILE] [--write-baseline FILE]
```

`coverage` joins the conformance rules with the
[requirement catalog](../spec-coverage.md#the-requirement-catalog). For each
LSP version it counts the MUST, SHOULD, and MAY requirements, says how
many a rule enforces, and lists them: covered ones with the rules that
cite them, uncovered ones with the start of their text. It talks to no
server.

```bash
lspdev coverage --spec 3.17
lspdev coverage --summary --baseline testdata/coverage/baseline.json
```

```text
LSP 3.17: 227 requirements
  MUST    11/50 covered
  SHOULD  5/162 covered
  MAY     0/15 covered
  covered:
    3.17/requestMessage/MUST-001                     LSP-BASE-003, LSP-BASE-009
    3.17/textEditArray/MUST-001                      LSP-SEM-004
    ...
  uncovered:
    3.17/notificationMessage/MUST_NOT-001            A processed notification message must not send a response back.
    ...
```

A rule covers a requirement by citing its ID in its `Requirements`, and
only for the versions the rule applies to. A requirement two rules cite
lists both.

## Baselines

A baseline is the covered requirement IDs of each version, as JSON:

```json
{
  "3.17": [
    "3.17/requestMessage/MUST-001",
    "3.17/responseMessage/MUST-001"
  ]
}
```

With `--baseline`, `coverage` compares the rules against the file. A
requirement the baseline covers and no rule covers now is lost, and any
loss fails the command with class 30. Gains are reported and do not fail.
Record them with `--write-baseline`, which writes the current coverage,
sorted and indented so it diffs well in review.

```mermaid
flowchart LR
  rules[rule registry] --> join
  catalog[requirement catalog] --> join[join per version]
  join --> covered[covered IDs]
  covered --> cmp{compare with baseline}
  base[testdata/coverage/baseline.json] --> cmp
  cmp -->|a requirement lost| fail[exit 30]
  cmp -->|equal or gained| ok[exit 0]
```

lspdev's own baseline is `testdata/coverage/baseline.json`. `xdrun
conformance` checks it, `xdrun ci` runs that task, and a test fails when
the file is out of date in either direction. So a change that adds
coverage records it, and a change that removes a rule cannot pass CI
quietly.

## Flags

`--spec 3.17|3.18|all`
:   The versions to report. Default `all`.

`--level must|should|may`
:   List requirements at this level. Repeatable. The default lists MUST
    and SHOULD. The counts always cover every level.

`--summary`
:   Print only the counts.

`--baseline FILE`
:   Compare with this baseline and fail with class 30 on a loss.

`--write-baseline FILE`
:   Write the current coverage of the reported versions to this file.

## Exit classes

| Code | When |
| --- | --- |
| 0 | Done, and no requirement was lost against `--baseline` |
| 2 | Bad flags, or a baseline that cannot be read |
| 30 | A requirement the baseline covers is no longer covered |
