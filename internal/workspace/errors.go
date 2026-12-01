package workspace

import "fmt"

// StaleVersionError reports a text document edit for a version the
// document is not at. A versioned edit against a file that is not open
// counts as stale too.
type StaleVersionError struct {
	URI  string
	Want int32
	Have int32
	Open bool
}

func (e *StaleVersionError) Error() string {
	if !e.Open {
		return fmt.Sprintf("%s: edit is for version %d, but the document is not open", e.URI, e.Want)
	}
	return fmt.Sprintf("%s: edit is for version %d, document is at %d", e.URI, e.Want, e.Have)
}

// FileExistsError reports a create or rename onto an existing file without
// overwrite or ignoreIfExists.
type FileExistsError struct{ URI string }

func (e *FileExistsError) Error() string { return e.URI + ": already exists" }

// FileNotFoundError reports an edit, rename, or delete of a missing file.
type FileNotFoundError struct{ URI string }

func (e *FileNotFoundError) Error() string { return e.URI + ": no such file" }

// DirectoryNotEmptyError reports a non-recursive delete of a folder that
// holds files.
type DirectoryNotEmptyError struct{ URI string }

func (e *DirectoryNotEmptyError) Error() string {
	return e.URI + ": folder is not empty and the delete is not recursive"
}

// UnknownAnnotationError reports an annotationId missing from
// changeAnnotations.
type UnknownAnnotationError struct{ ID string }

func (e *UnknownAnnotationError) Error() string {
	return fmt.Sprintf("annotation %q is not defined in changeAnnotations", e.ID)
}

// UnsupportedEditError reports an edit the workspace cannot apply
// faithfully, such as a snippet text edit.
type UnsupportedEditError struct{ Reason string }

func (e *UnsupportedEditError) Error() string { return "unsupported edit: " + e.Reason }

// OperationError locates the failing operation of a WorkspaceEdit.
type OperationError struct {
	Err error
	// Kind is "edit", "create", "rename", "delete", or "changes".
	Kind string
	URI  string
	// Index is the position in documentChanges, or -1 for changes.
	Index int
}

func (e *OperationError) Error() string {
	if e.Index < 0 {
		return fmt.Sprintf("changes[%s]: %v", e.URI, e.Err)
	}
	return fmt.Sprintf("documentChanges[%d] (%s %s): %v", e.Index, e.Kind, e.URI, e.Err)
}

func (e *OperationError) Unwrap() error { return e.Err }
