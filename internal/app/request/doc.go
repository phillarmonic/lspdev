package request

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/fixture"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
)

// Doc is a file as lspdev opens it on the server.
type Doc struct {
	fixture *fixture.Fixture
	text    *document.Text
	// Path is the file as given on the command line.
	Path     string
	URI      string
	Language string
	// Text is what lspdev sends: the file, with markers stripped when it
	// was loaded for a marker location.
	Text string
}

// LoadDoc reads path. With markers set, {|name} and {[name}...{name]}
// markers are parsed and stripped. An empty language means the file
// extension, such as "go" for main.go.
func LoadDoc(path, language string, markers bool) (*Doc, error) {
	b, err := os.ReadFile(path) //nolint:gosec // G304: the user names the file to open
	if err != nil {
		return nil, errclass.Usage{Err: err, Msg: "read " + path}
	}
	d := &Doc{Path: path, URI: session.FileURI(path), Language: language, Text: string(b)}
	if d.Language == "" {
		d.Language = strings.TrimPrefix(filepath.Ext(path), ".")
	}
	if d.Language == "" {
		d.Language = "plaintext"
	}
	if markers {
		if d.fixture, err = fixture.Parse(d.Text, fixture.Options{File: path}); err != nil {
			return nil, err
		}
		d.Text = d.fixture.Text()
	}
	d.text = document.NewText(d.Text)
	return d, nil
}

// Open sends didOpen for the document.
func (d *Doc) Open(ctx context.Context, c *client.Client) error {
	if err := c.DidOpen(ctx, d.URI, d.Language, d.Text); err != nil {
		return session.Classify(err, c.Link().Process())
	}
	return nil
}

// Range resolves loc, which must name this document, in enc.
func (d *Doc) Range(loc Location, enc document.Encoding) (document.Range, error) {
	if loc.Marker != "" {
		if d.fixture == nil {
			return document.Range{}, errclass.Internal{Err: fmt.Errorf("%s was not loaded for markers", d.Path)}
		}
		return d.fixture.Range(loc.Marker, enc)
	}
	start, err := d.point(loc.Start, enc)
	if err != nil {
		return document.Range{}, err
	}
	end, err := d.point(loc.End, enc)
	if err != nil {
		return document.Range{}, err
	}
	return document.Range{Start: start, End: end}, nil
}

func (d *Doc) point(p Point, enc document.Encoding) (document.Position, error) {
	if p.Line > d.text.LineCount() {
		return document.Position{}, errclass.Usage{Msg: fmt.Sprintf("%s has %d lines, so line %d does not exist", d.Path, d.text.LineCount(), p.Line)}
	}
	// #nosec G115 -- ParseLocation keeps both at least 1, and Convert rejects a column past the line
	pos, err := d.text.Convert(document.Position{Line: uint32(p.Line - 1), Character: uint32(p.Col - 1)}, document.UTF32, enc)
	if err != nil {
		return document.Position{}, errclass.Usage{Err: err, Msg: fmt.Sprintf("%s:%d:%d", d.Path, p.Line, p.Col)}
	}
	return pos, nil
}

// Point turns a wire position in enc back into a 1-based line and
// character column, for printing. It falls back to the raw numbers when
// the position does not fit the text.
func (d *Doc) Point(p lsp318.Position, enc document.Encoding) Point {
	q, err := d.text.Convert(document.Position{Line: p.Line, Character: p.Character}, enc, document.UTF32)
	if err != nil {
		q = document.Position{Line: p.Line, Character: p.Character}
	}
	return Point{Line: int(q.Line) + 1, Col: int(q.Character) + 1}
}

func wireRange(r document.Range) lsp318.Range {
	return lsp318.Range{
		Start: lsp318.Position{Line: r.Start.Line, Character: r.Start.Character},
		End:   lsp318.Position{Line: r.End.Line, Character: r.End.Character},
	}
}
