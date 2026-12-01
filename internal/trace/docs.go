package trace

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"

	"github.com/phillarmonic/lspdev/internal/document"
)

// Documents rebuilds the client's open documents from a recording's
// didOpen, didChange, and didClose notifications, in the position
// encoding the server chose in its initialize answer.
type Documents struct {
	docs map[string]*document.Document
	enc  document.Encoding
	// initID is the id of the client's initialize request, to find the
	// answer that names the encoding.
	initID string
}

// NewDocuments starts with no documents and the default encoding.
func NewDocuments() *Documents {
	return &Documents{docs: map[string]*document.Document{}, enc: document.UTF16}
}

// Encoding is the negotiated position encoding.
func (d *Documents) Encoding() document.Encoding { return d.enc }

// Get returns the document with uri as it stands, or nil.
func (d *Documents) Get(uri string) *document.Document { return d.docs[uri] }

// URIs lists the open documents.
func (d *Documents) URIs() []string {
	out := make([]string, 0, len(d.docs))
	for u := range d.docs {
		out = append(out, u)
	}
	return out
}

type envelope struct {
	Method string         `json:"method"`
	ID     jsontext.Value `json:"id"`
	Result jsontext.Value `json:"result"`
	Params jsontext.Value `json:"params"`
}

// decodeEnvelope reads the members Apply needs. A message that is not
// a JSON-RPC object changes no document, so it reports false.
func decodeEnvelope(msg jsontext.Value) (envelope, bool) {
	var m envelope
	return m, json.Unmarshal(msg, &m) == nil
}

// Apply moves the documents past one entry. Entries that change no
// document are ignored. A change that does not apply is an error: the
// recording and the documents no longer agree.
func (d *Documents) Apply(e Entry) error {
	if len(e.Message) == 0 {
		return nil
	}
	m, ok := decodeEnvelope(e.Message)
	if !ok {
		return nil
	}
	switch {
	case e.From == Client && m.Method == "initialize":
		d.initID = string(m.ID)
	case e.From == Server && m.Method == "" && d.initID != "" && string(m.ID) == d.initID:
		var r struct {
			Capabilities struct {
				PositionEncoding string `json:"positionEncoding"`
			} `json:"capabilities"`
		}
		if json.Unmarshal(m.Result, &r) == nil && r.Capabilities.PositionEncoding != "" {
			if enc, err := document.ParseEncoding(r.Capabilities.PositionEncoding); err == nil {
				d.enc = enc
			}
		}
	case e.From != Client:
	case m.Method == "textDocument/didOpen":
		var p struct {
			TextDocument struct {
				URI        string `json:"uri"`
				LanguageID string `json:"languageId"`
				Text       string `json:"text"`
				Version    int32  `json:"version"`
			} `json:"textDocument"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return fmt.Errorf("entry %d: didOpen: %w", e.Seq, err)
		}
		td := p.TextDocument
		d.docs[td.URI] = document.New(td.URI, td.LanguageID, td.Version, td.Text, d.enc)
	case m.Method == "textDocument/didChange":
		var p struct {
			TextDocument struct {
				URI     string `json:"uri"`
				Version int32  `json:"version"`
			} `json:"textDocument"`
			ContentChanges []struct {
				Range *document.Range `json:"range"`
				Text  string          `json:"text"`
			} `json:"contentChanges"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return fmt.Errorf("entry %d: didChange: %w", e.Seq, err)
		}
		doc := d.docs[p.TextDocument.URI]
		if doc == nil {
			return fmt.Errorf("entry %d: didChange for %s, which is not open", e.Seq, p.TextDocument.URI)
		}
		changes := make([]document.Change, len(p.ContentChanges))
		for i, c := range p.ContentChanges {
			changes[i] = document.Change{Range: c.Range, Text: c.Text}
		}
		if err := doc.ApplyChanges(p.TextDocument.Version, changes); err != nil {
			return fmt.Errorf("entry %d: %w", e.Seq, err)
		}
	case m.Method == "textDocument/didClose":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			return fmt.Errorf("entry %d: didClose: %w", e.Seq, err)
		}
		delete(d.docs, p.TextDocument.URI)
	}
	return nil
}

// Rebuild replays every entry and returns the documents at the end.
func Rebuild(rec *Recording) (*Documents, error) {
	d := NewDocuments()
	for _, e := range rec.Entries {
		if err := d.Apply(e); err != nil {
			return d, err
		}
	}
	return d, nil
}
