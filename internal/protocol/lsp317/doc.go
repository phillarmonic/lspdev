// Package lsp317 holds the LSP 3.17 message types, generated from the vendored
// 3.17 metaModel. Every *_gen.go file is generated: regenerate with
// `go generate ./internal/protocol/...` and never edit it by hand.
package lsp317

//go:generate go run ../../metamodel/gen/cmd/protogen -version 3.17 -package lsp317 -out .
