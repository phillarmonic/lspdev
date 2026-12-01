// Package release builds the checksummed archives lspdev publishes.
//
// It cross-compiles the CLI for every supported platform, writes one archive
// per triple with deterministic member timestamps, and records a
// SHA256SUMS file beside them. The pack command stamps the version fields by
// ldflags so an archive reports where it came from.
package release
