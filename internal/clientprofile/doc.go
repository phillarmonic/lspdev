// Package clientprofile holds the client capability profiles lspdev sends
// in initialize: a minimal client, a maximal client generated from the
// metaModel, and captures of real editors (VS Code, Neovim, Zed, LSP4IJ,
// Helix).
//
// A profile is stored once, as the client sends it, together with the
// client release and the method it was captured with. For gives the
// profile trimmed to one spec version: properties that version's metaModel
// does not define are dropped and reported, so a 3.17 run never advertises
// a 3.18-only capability. Resolve adds user overrides as JSON merge
// patches, and Matrix expands profile and spec lists into run cells.
package clientprofile

//go:generate go run ./internal/genmaximal
