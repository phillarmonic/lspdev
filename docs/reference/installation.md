---
description: "Install lspdev with go install or from a checkout, verify the build, and pack a checksummed archive."
---

# Install lspdev

lspdev is one binary for Linux, macOS, and Windows on amd64 and arm64. It
needs Go 1.27 to build and nothing at run time except the language server you
test.

## With go install

```bash
go install github.com/phillarmonic/lspdev/cmd/lspdev@latest
lspdev version
```

Pin a version in CI instead of `@latest`, for example
`@v0.1.0`, so a new release never changes a passing build.

## From a checkout

```bash
git clone https://github.com/phillarmonic/lspdev
cd lspdev
xdrun install        # go install ./cmd/lspdev
```

`xdrun build` writes the binary to `bin/lspdev` instead of installing it.
Without [drun](https://github.com/phillarmonic/drun), use
`go build -o bin/lspdev ./cmd/lspdev`.

## Release archives

GitHub Releases attach checksummed archives for Linux, macOS, and Windows on
amd64 and arm64:

`lspdev_<version>_<os>_<arch>.tar.gz` for Linux and macOS, and `.zip` for
Windows. Each archive contains one binary, `lspdev` or `lspdev.exe`, and
`SHA256SUMS` sits beside them in GNU `sha256sum` two-space format.

Pack them locally:

```bash
xdrun pack
```

`xdrun pack` cross-compiles all six triples with `CGO_ENABLED=0` and
`-trimpath`, stamps version, commit, and build time by ldflags, writes `dist/`,
then unpacks the **host** triple archive and runs `lspdev --format json
version` and the rule list from it. The smoke run asserts the stamped commit
and `build_time_policy`, so a broken stamping fails the pack instead of
shipping. Cross-compiled archives are not executed on the pack host.

Verify a download:

```bash
cd dist
sha256sum -c SHA256SUMS   # Linux
shasum -a 256 -c SHA256SUMS   # macOS
```

Build-time policy in `lspdev version`:

| `build_time_policy` | When |
| --- | --- |
| `source_date_epoch` | `SOURCE_DATE_EPOCH` was set while packing |
| `git_commit` | pack used the HEAD committer unix time |
| `vcs_time` | Go embedded `vcs.time` (`go install` of a module version) |
| `unknown` | unstamped local build |

Reproducible timestamps use that unix epoch for archive member mtimes as well
as `build_time`. Set `SOURCE_DATE_EPOCH` to rebuild a bit-identical archive,
and `LSPDEV_VERSION` to override the version taken from `git describe`.

## Check the build

`lspdev version` prints the build identity. With `--format json` it prints
the same fields as [mcpdev](https://github.com/phillarmonic/mcpdev), so a
script can read either tool:

```console
$ lspdev --format json version
{"ok":true,"command":"version","result":{"version":"0.1.0","commit":"eae633ce2a90...","build_time":"2026-11-26T11:57:35Z","build_time_policy":"vcs_time","goos":"darwin","goarch":"arm64","snapshot_schema":1}}
```

A build from a checkout without a tag reports a pseudo-version such as
`0.0.0-20261127111719-93f4de2e31e7`. The [version reference](cli/version.md)
describes every field.

## On Windows

The binary is `lspdev.exe`. Pass the server argv after `--` exactly as on
other platforms; lspdev never runs it through a shell, so quoting is not
needed for arguments with spaces. Platform caveats are in
[troubleshooting](../guides/troubleshooting.md).

## In GitHub Actions

[`phillarmonic/setup-lspdev`](https://github.com/phillarmonic/setup-lspdev) is
planned and will install a release archive, check it against `SHA256SUMS`, and
add it to `PATH`. Until it ships, pin the module version with `go install` in
the workflow. The full gate is in
[Run lspdev in GitHub Actions](../guides/github-actions.md).
