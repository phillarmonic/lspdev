# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-01

### Added

- Project scaffold: `lspdev` CLI with a self-registering command registry,
  `lspdev version` with mcpdev-compatible JSON fields, Drun task suite, and CI
  on Linux, macOS, and Windows.
- Dogfood suite and integration test for the POG language server
  (`testdata/dogfood/pog`), which checks UTF-16 positions after accented
  identifiers, and a tutorial that walks through it.
- Reference calibration integration test that checks gopls and
  typescript-language-server on clean and broken workspaces, exercising
  diagnostics, code actions, formatting, and rename.
- Rule audit test that fails when a conformance rule has no mapped lab fault,
  no negative test, a malformed section, or a requirement missing from the
  coverage baseline, with an optional check of sections against the upstream
  specification anchors.
- CI runs `xdrun matrix` on Linux, macOS, and Windows, and the
  troubleshooting guide covers exit classes and platform caveats.
- MIT license.
- Release-ready README with a reproducible failing check, the numbers behind
  it, a comparison table, and limitations.
- Documentation for installation, the first-check tutorial, GitHub Actions,
  and AI agents, which were placeholders, plus a comparison page and an FAQ.
- `xdrun pack` cross-compiles checksummed archives for Linux, macOS, and
  Windows on amd64 and arm64 into `dist/`, with a `SHA256SUMS` file in GNU
  format. It stamps version, commit, and build time by ldflags, then unpacks
  the host archive and asserts the stamped commit and `build_time_policy`
  before finishing. A tag-triggered release workflow re-runs `xdrun ci` and
  publishes the archives with the changelog section as release notes.
- The scenario suite JSON Schema is published at
  [schemas/suite.v1.json](https://phillarmonic.github.io/lspdev/schemas/suite.v1.json)
  so an editor validates a suite as it is typed. A test fails when the site
  copy differs from the embedded schema or when `$id` stops naming that URL.

### Changed

### Deprecated

### Removed

### Fixed

- `check --root DIR` now opens that directory's files; it used to name the
  root to the server while still opening the current directory.
- A union member such as `semanticTokensProvider` is now judged against the
  branch that declares every property, so typescript-language-server's
  `documentSelector` no longer raises `LSP-SHAPE-006`.
- A response with neither `result` nor `error` no longer leaves the call
  waiting until timeout; it settles with a `null` result and is still reported
  as `LSP-BASE-005`.
- Waiting for push diagnostics now settles when the server publishes without
  a `version`.
- File URIs with Windows drive letters (including an encoded `c%3A`), UNC
  shares, spaces, and non-ASCII names now round-trip on every platform, and
  location assertions treat drive-letter case and encoding as equal.

### Security

[Unreleased]: https://github.com/phillarmonic/lspdev/commits/HEAD
[0.1.0]: https://github.com/phillarmonic/lspdev/releases/tag/v0.1.0
