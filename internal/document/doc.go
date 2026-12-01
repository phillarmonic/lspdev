// Package document models text documents the way an LSP client does: a
// line index, position conversion in every position encoding, content
// changes with version tracking, and TextEdit application with the
// specification's overlap and ordering rules.
//
// Every column lspdev computes goes through this package; nothing else
// converts between bytes, runes, and UTF-16 code units.
package document
