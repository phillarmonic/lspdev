package document

import (
	"fmt"
	"strings"
)

// Document is an open text document: content plus the version the client
// last announced.
type Document struct {
	text       *Text
	URI        string
	LanguageID string
	Encoding   Encoding
	Version    int32
}

// New opens a document at version.
func New(uri, languageID string, version int32, content string, enc Encoding) *Document {
	return &Document{URI: uri, LanguageID: languageID, Version: version, Encoding: enc, text: NewText(content)}
}

// Text returns the current content.
func (d *Document) Text() *Text { return d.text }

// Content returns the current content as a string.
func (d *Document) Content() string { return d.text.String() }

// Change is a TextDocumentContentChangeEvent. A nil Range replaces the whole
// document.
type Change struct {
	Range *Range
	Text  string
}

// VersionError reports a version that does not increase.
type VersionError struct {
	URI      string
	Current  int32
	Proposed int32
}

func (e *VersionError) Error() string {
	return fmt.Sprintf("%s: version %d does not follow %d", e.URI, e.Proposed, e.Current)
}

// ChangeError locates a content change that could not be applied.
type ChangeError struct {
	Err   error
	Index int
}

func (e *ChangeError) Error() string { return fmt.Sprintf("content change %d: %v", e.Index, e.Err) }
func (e *ChangeError) Unwrap() error { return e.Err }

// ApplyChanges applies a didChange notification: changes in order, each
// against the result of the previous one, then moves to version. The
// specification requires version to increase. On error the document is
// unchanged.
func (d *Document) ApplyChanges(version int32, changes []Change) error {
	if version <= d.Version {
		return &VersionError{URI: d.URI, Current: d.Version, Proposed: version}
	}
	text := d.text
	for i, c := range changes {
		if c.Range == nil {
			text = NewText(c.Text)
			continue
		}
		start, end, err := text.Span(*c.Range, d.Encoding)
		if err != nil {
			return &ChangeError{Index: i, Err: err}
		}
		s := text.String()
		text = NewText(s[:start] + c.Text + s[end:])
	}
	d.text = text
	d.Version = version
	return nil
}

// Replace sets the content without a version check, as applying a
// WorkspaceEdit does before the client announces the new version.
func (d *Document) Replace(content string) { d.text = NewText(content) }

// Clone returns an independent copy.
func (d *Document) Clone() *Document {
	c := *d
	return &c
}

// LineEndings reports which line break styles the content uses.
func (d *Document) LineEndings() []string {
	s := d.text.String()
	var out []string
	if n := strings.Count(s, "\r\n"); n > 0 {
		out = append(out, "CRLF")
	}
	if strings.Count(s, "\n") > strings.Count(s, "\r\n") {
		out = append(out, "LF")
	}
	if strings.Count(s, "\r") > strings.Count(s, "\r\n") {
		out = append(out, "CR")
	}
	return out
}
