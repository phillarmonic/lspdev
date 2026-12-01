package workspace

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// Result describes an applied WorkspaceEdit.
type Result struct {
	// Changed lists the URIs whose content, existence, or name changed,
	// sorted.
	Changed []string `json:"changed"`
	// Annotations lists the change annotation ids the edit used, sorted.
	Annotations []string `json:"annotations"`
	// NeedsConfirmation is true when a used annotation asks for user
	// confirmation.
	NeedsConfirmation bool `json:"needsConfirmation"`
}

// Apply applies edit atomically: on error the workspace is unchanged.
//
// The edit is decoded as LSP 3.18, whose WorkspaceEdit is a superset of
// 3.17's. When documentChanges is present, changes is ignored, as a client
// that supports documentChanges does. Each open document that a text edit
// touches moves to the next version once the whole edit has applied.
func (w *Workspace) Apply(edit *lsp318.WorkspaceEdit) (*Result, error) {
	work := w.clone()
	a := &applier{ws: work, annotations: edit.ChangeAnnotations, changed: map[string]bool{}, used: map[string]bool{}, edited: map[string]bool{}}
	var err error
	if edit.DocumentChanges != nil {
		err = a.documentChanges(edit.DocumentChanges)
	} else {
		err = a.changes(edit.Changes)
	}
	if err != nil {
		return nil, err
	}
	for uri := range a.edited {
		if f, ok := work.files[uri]; ok && f.open {
			f.doc.Version++
		}
	}
	w.files = work.files
	res := &Result{Changed: slices.Sorted(maps.Keys(a.changed)), Annotations: slices.Sorted(maps.Keys(a.used))}
	for id := range a.used {
		if c := edit.ChangeAnnotations[id]; c.NeedsConfirmation != nil && *c.NeedsConfirmation {
			res.NeedsConfirmation = true
		}
	}
	return res, nil
}

type applier struct {
	ws          *Workspace
	annotations map[lsp318.ChangeAnnotationIdentifier]lsp318.ChangeAnnotation
	changed     map[string]bool
	used        map[string]bool
	edited      map[string]bool
}

func (a *applier) annotate(id *lsp318.ChangeAnnotationIdentifier) error {
	if id == nil {
		return nil
	}
	if _, ok := a.annotations[*id]; !ok {
		return &UnknownAnnotationError{ID: *id}
	}
	a.used[*id] = true
	return nil
}

func (a *applier) documentChanges(ops []lsp318.WorkspaceEditDocumentChanges) error {
	for i, op := range ops {
		var kind, uri string
		var err error
		switch v := op.Value.(type) {
		case lsp318.TextDocumentEdit:
			kind, uri = "edit", string(v.TextDocument.URI)
			err = a.textDocumentEdit(v)
		case lsp318.CreateFile:
			kind, uri = "create", string(v.URI)
			err = a.create(v)
		case lsp318.RenameFile:
			kind, uri = "rename", string(v.OldURI)
			err = a.rename(v)
		case lsp318.DeleteFile:
			kind, uri = "delete", string(v.URI)
			err = a.delete(v)
		default:
			err = &UnsupportedEditError{Reason: "documentChanges entry holds no operation"}
		}
		if err != nil {
			return &OperationError{Index: i, Kind: kind, URI: uri, Err: err}
		}
	}
	return nil
}

func (a *applier) changes(changes map[protocol.DocumentURI][]lsp318.TextEdit) error {
	for _, uri := range slices.Sorted(maps.Keys(changes)) {
		edits := make([]document.TextEdit, len(changes[uri]))
		for i, e := range changes[uri] {
			edits[i] = textEdit(e.Range, e.NewText)
		}
		if err := a.editText(string(uri), edits); err != nil {
			return &OperationError{Index: -1, Kind: "changes", URI: string(uri), Err: err}
		}
	}
	return nil
}

func (a *applier) textDocumentEdit(e lsp318.TextDocumentEdit) error {
	uri := string(e.TextDocument.URI)
	f, ok := a.ws.files[uri]
	if !ok {
		return &FileNotFoundError{URI: uri}
	}
	if want, versioned := e.TextDocument.Version.Get(); versioned {
		if !f.open || f.doc.Version != want {
			return &StaleVersionError{URI: uri, Want: want, Have: f.doc.Version, Open: f.open}
		}
	}
	edits := make([]document.TextEdit, 0, len(e.Edits))
	for _, item := range e.Edits {
		switch v := item.Value.(type) {
		case lsp318.TextEdit:
			edits = append(edits, textEdit(v.Range, v.NewText))
		case lsp318.AnnotatedTextEdit:
			if err := a.annotate(&v.AnnotationID); err != nil {
				return err
			}
			edits = append(edits, textEdit(v.Range, v.NewText))
		case lsp318.SnippetTextEdit:
			return &UnsupportedEditError{Reason: "snippet text edits need snippet expansion, which lspdev does not do yet"}
		default:
			return &UnsupportedEditError{Reason: "text edit holds no value"}
		}
	}
	return a.editText(uri, edits)
}

func (a *applier) editText(uri string, edits []document.TextEdit) error {
	f, ok := a.ws.files[uri]
	if !ok {
		return &FileNotFoundError{URI: uri}
	}
	out, err := document.ApplyEdits(f.doc.Text(), edits, a.ws.enc)
	if err != nil {
		return err
	}
	f.doc.Replace(out)
	a.changed[uri] = true
	a.edited[uri] = true
	return nil
}

func textEdit(r lsp318.Range, newText string) document.TextEdit {
	return document.TextEdit{
		Range: document.Range{
			Start: document.Position{Line: r.Start.Line, Character: r.Start.Character},
			End:   document.Position{Line: r.End.Line, Character: r.End.Character},
		},
		NewText: newText,
	}
}

func flag(b *bool) bool { return b != nil && *b }

func (a *applier) create(c lsp318.CreateFile) error {
	if err := a.annotate(c.AnnotationID); err != nil {
		return err
	}
	uri := string(c.URI)
	var overwrite, ignore bool
	if c.Options != nil {
		overwrite, ignore = flag(c.Options.Overwrite), flag(c.Options.IgnoreIfExists)
	}
	if _, exists := a.ws.files[uri]; exists {
		switch {
		case overwrite:
		case ignore:
			return nil
		default:
			return &FileExistsError{URI: uri}
		}
	}
	a.ws.files[uri] = file{doc: document.New(uri, "", 0, "", a.ws.enc)}
	a.changed[uri] = true
	return nil
}

func (a *applier) rename(r lsp318.RenameFile) error {
	if err := a.annotate(r.AnnotationID); err != nil {
		return err
	}
	from, to := string(r.OldURI), string(r.NewURI)
	var overwrite, ignore bool
	if r.Options != nil {
		overwrite, ignore = flag(r.Options.Overwrite), flag(r.Options.IgnoreIfExists)
	}
	moves := map[string]string{}
	if _, ok := a.ws.files[from]; ok {
		moves[from] = to
	} else {
		for _, u := range a.ws.under(from) {
			moves[u] = strings.TrimSuffix(to, "/") + strings.TrimPrefix(u, strings.TrimSuffix(from, "/"))
		}
	}
	if len(moves) == 0 {
		return &FileNotFoundError{URI: from}
	}
	for _, dst := range moves {
		if _, exists := a.ws.files[dst]; exists && !overwrite {
			if ignore {
				return nil
			}
			return &FileExistsError{URI: dst}
		}
	}
	for _, src := range slices.Sorted(maps.Keys(moves)) {
		dst := moves[src]
		f := a.ws.files[src]
		delete(a.ws.files, src)
		f.doc.URI = dst
		a.ws.files[dst] = f
		a.changed[src], a.changed[dst] = true, true
	}
	return nil
}

func (a *applier) delete(d lsp318.DeleteFile) error {
	if err := a.annotate(d.AnnotationID); err != nil {
		return err
	}
	uri := string(d.URI)
	var recursive, ignore bool
	if d.Options != nil {
		recursive, ignore = flag(d.Options.Recursive), flag(d.Options.IgnoreIfNotExists)
	}
	if _, ok := a.ws.files[uri]; ok {
		delete(a.ws.files, uri)
		a.changed[uri] = true
		return nil
	}
	inside := a.ws.under(uri)
	switch {
	case len(inside) == 0 && ignore:
		return nil
	case len(inside) == 0:
		return &FileNotFoundError{URI: uri}
	case !recursive:
		return &DirectoryNotEmptyError{URI: uri}
	}
	for _, u := range inside {
		delete(a.ws.files, u)
		a.changed[u] = true
	}
	return nil
}

// IsConflict reports whether err is a stale version or overlapping edit,
// the two failures the specification treats as the server's fault.
func IsConflict(err error) bool {
	var stale *StaleVersionError
	var overlap *document.OverlapError
	return errors.As(err, &stale) || errors.As(err, &overlap)
}
