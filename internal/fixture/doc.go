// Package fixture turns marker-annotated test documents into clean text
// plus named positions and ranges, and resolves the two other position
// forms scenarios accept: text anchors and explicit line/character pairs.
// Every position goes through internal/document, so columns are counted in
// the negotiated encoding.
package fixture
