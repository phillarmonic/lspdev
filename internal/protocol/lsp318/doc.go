// Package lsp318 holds the LSP 3.18 message types, generated from the vendored
// 3.18 metaModel. Every *_gen.go file is generated: regenerate with
// `go generate ./internal/protocol/...` and never edit it by hand.
package lsp318

//go:generate go run ../../metamodel/gen/cmd/protogen -version 3.18 -package lsp318 -out .
