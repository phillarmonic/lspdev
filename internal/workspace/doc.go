// Package workspace is an in-memory set of files that applies
// WorkspaceEdits the way a client must: documentChanges in order, version
// checks on text document edits, create, rename, and delete options, and
// change annotations. An edit applies completely or not at all.
package workspace
