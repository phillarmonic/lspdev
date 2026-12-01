---
description: "Print the lspdev build identity."
---

# lspdev version

`lspdev version` prints the version, commit, build time and its source policy, platform, and snapshot schema. With `--format json` it prints one deterministic envelope whose fields match mcpdev.

```bash
lspdev version
lspdev --format json version
```

```json
{"ok":true,"command":"version","result":{"version":"0.1.0","commit":"eae633ce2a90...","build_time":"2026-11-26T11:57:35Z","build_time_policy":"vcs_time","goos":"darwin","goarch":"arm64","snapshot_schema":1}}
```

`build_time_policy` says where the build time came from: `source_date_epoch` or
`git_commit` for packed release builds, `vcs_time` when Go embedded VCS data,
and `unknown` for an unstamped local build.

It exits 0, or 2 when given an argument.
