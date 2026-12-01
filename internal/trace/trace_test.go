package trace

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/testkit"
)

const labText = "# café 𝄞 notes\nlet x = 1\nlet y = x + z  # é\n"

// record runs a lab session that opens, edits, and queries a document
// whose text needs every position encoding to agree, and returns it.
func record(t *testing.T) *Recording {
	t.Helper()
	var mu sync.Mutex
	rec := &Recording{Header: NewHeader()}
	rec.Header.Spec, rec.Header.Client = "3.17", "vscode"
	tap := func(ev jsonrpc.Event) {
		mu.Lock()
		defer mu.Unlock()
		rec.Entries = append(rec.Entries, FromEvent(ev, Client))
	}
	ctx := t.Context()
	s, err := session.Open(ctx, session.Target{Argv: []string{testkit.LabLSP(t)}, Spec: "3.17", Client: "vscode"}, client.Config{Tap: tap})
	if err != nil {
		t.Fatal(err)
	}
	c := s.Client
	uri := "file:///w/main.lab"
	if err := c.DidOpen(ctx, uri, "lab", labText); err != nil {
		t.Fatal(err)
	}
	// Insert after the 𝄞, which is two UTF-16 units, then define z.
	at := func(l, ch uint32) *document.Range {
		return &document.Range{Start: document.Position{Line: l, Character: ch}, End: document.Position{Line: l, Character: ch}}
	}
	if err := c.DidChange(ctx, uri, document.Change{Range: at(0, 9), Text: " ✓"}, document.Change{Range: at(3, 0), Text: "let z = 2 # ü\n"}); err != nil {
		t.Fatal(err)
	}
	pos := map[string]any{"textDocument": map[string]any{"uri": uri}, "position": map[string]any{"line": 2, "character": 8}}
	for _, m := range []string{"textDocument/hover", "textDocument/definition", "textDocument/references", "textDocument/completion"} {
		p := pos
		if m == "textDocument/references" {
			p = map[string]any{"textDocument": pos["textDocument"], "position": pos["position"], "context": map[string]any{"includeDeclaration": true}}
		}
		if _, err := c.Request[jsontext.Value](ctx, m, p); err != nil {
			t.Fatalf("%s: %v", m, err)
		}
	}
	if _, err := c.PullDiagnostics(ctx, uri); err != nil {
		t.Fatal(err)
	}
	if err := c.DidClose(ctx, uri); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	return rec
}

func TestRoundTripIsByteIdentical(t *testing.T) {
	rec := record(t)
	// A frame with anomalies keeps its raw bytes, invalid UTF-8 and all.
	rec.Entries = append(rec.Entries, FromEvent(jsonrpc.Event{
		Direction: jsonrpc.Inbound, Seq: 999, Raw: []byte("Content-Length: 3\n\n{\xff}"),
		Anomalies: []jsonrpc.Anomaly{{Kind: jsonrpc.LFSeparator, Offset: 17}},
	}, Client))
	first, err := Encode(rec)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Read(bytes.NewReader(first))
	if err != nil {
		t.Fatal(err)
	}
	second, err := Encode(back)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("round trip changed the bytes:\n%s\n---\n%s", first, second)
	}
	last := back.Entries[len(back.Entries)-1]
	if string(last.Raw) != "Content-Length: 3\n\n{\xff}" || len(last.Message) != 0 || last.From != Server {
		t.Fatalf("%+v", last)
	}
	if len(back.Entries) < 15 || back.Header.RunID == "" || back.Header.RunID[14] != '7' {
		t.Fatalf("header %+v, %d entries", back.Header, len(back.Entries))
	}
}

func TestReadRefusesOtherFiles(t *testing.T) {
	for doc, want := range map[string]string{
		"":                                      "no header",
		`{"format":"other","version":1}` + "\n": `format "other"`,
		`{"format":"lspdev-recording","version":2,"run_id":"x"}`:             "version 2",
		`{"format":"lspdev-recording","version":1,"run_id":"x"}` + "\n[1]\n": "not a JSON object",
	} {
		_, err := Read(strings.NewReader(doc))
		if _, ok := errors.AsType[*FormatError](err); !ok || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", doc, err)
		}
	}
}

func TestRedactedRangesStayValid(t *testing.T) {
	rec := record(t)
	red, err := Redact(rec)
	if err != nil {
		t.Fatal(err)
	}
	if !red.Header.Redacted {
		t.Error("header not marked redacted")
	}
	raw, _ := Encode(red)
	for _, secret := range []string{"café", "notes", "let x", "✓", "𝄞"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Errorf("redacted recording still holds %q", secret)
		}
	}
	orig, masked := NewDocuments(), NewDocuments()
	uriOf := map[string]string{} // request id -> document
	checked := 0
	for i, e := range red.Entries {
		if err := orig.Apply(rec.Entries[i]); err != nil {
			t.Fatal(err)
		}
		if err := masked.Apply(e); err != nil {
			t.Fatalf("redacted recording does not rebuild: %v", err)
		}
		for _, uri := range orig.URIs() {
			sameShape(t, orig.Get(uri).Content(), masked.Get(uri).Content())
		}
		uri := documentOf(e, uriOf)
		doc := masked.Get(uri)
		if doc == nil {
			continue
		}
		for _, p := range positions(e.Message) {
			if _, err := doc.Text().OffsetStrict(p, masked.Encoding()); err != nil {
				t.Errorf("entry %d: %v in the redacted document:\n%s", e.Seq, err, e.Message)
			}
			checked++
		}
	}
	if checked < 10 {
		t.Fatalf("only %d positions checked", checked)
	}
}

// sameShape checks two texts have the same lines, each the same length
// in UTF-8, UTF-16, and UTF-32.
func sameShape(t *testing.T, a, b string) {
	t.Helper()
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	if len(la) != len(lb) {
		t.Fatalf("line counts differ: %q vs %q", a, b)
	}
	for i := range la {
		if len(la[i]) != len(lb[i]) || utf8.RuneCountInString(la[i]) != utf8.RuneCountInString(lb[i]) ||
			len(utf16.Encode([]rune(la[i]))) != len(utf16.Encode([]rune(lb[i]))) {
			t.Fatalf("line %d differs in length: %q vs %q", i, la[i], lb[i])
		}
	}
}

// documentOf names the document a message is about: its params' text
// document or uri, or for a response, its request's.
func documentOf(e Entry, byID map[string]string) string {
	var m struct {
		Params struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			URI string `json:"uri"`
		} `json:"params"`
		Method string         `json:"method"`
		ID     jsontext.Value `json:"id"`
	}
	if json.Unmarshal(e.Message, &m) != nil {
		return ""
	}
	uri := m.Params.TextDocument.URI
	if uri == "" {
		uri = m.Params.URI
	}
	switch {
	case m.Method != "" && len(m.ID) > 0:
		byID[string(m.ID)] = uri
	case m.Method == "" && len(m.ID) > 0:
		return byID[string(m.ID)]
	}
	return uri
}

// positions finds every {line, character} object in a message.
func positions(msg jsontext.Value) []document.Position {
	var v any
	if json.Unmarshal(msg, &v) != nil {
		return nil
	}
	var out []document.Position
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			l, okL := x["line"].(float64)
			c, okC := x["character"].(float64)
			if okL && okC && len(x) == 2 {
				out = append(out, document.Position{Line: uint32(l), Character: uint32(c)})
			}
			for _, e := range x {
				walk(e)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(v)
	return out
}

func TestMaskKeepsWidths(t *testing.T) {
	in := "a é\t€𝄞\r\n"
	got := Mask(in)
	if got != "x ß\t•𝑥\r\n" {
		t.Fatalf("%q", got)
	}
	sameShape(t, in, got)
}
