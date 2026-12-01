package runner

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/phillarmonic/lspdev/internal/diagstore"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/fixture"
	feature "github.com/phillarmonic/lspdev/internal/scenario/ops"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// output is what an operation hands to the step's captures and
// assertions: the result, and the document the operation named.
type output struct {
	doc    string
	result jsontext.Value
}

// op runs one operation. A JSON-RPC error response comes back as a
// *jsonrpc.ResponseError, which expect_error can check; any other error
// ends the case.
type op func(ctx context.Context, c *caseRun, v any) (output, error)

// ops maps operation names to their implementations.
var ops = map[string]op{
	"open":        typed(openDoc),
	"change":      typed(changeDoc),
	"save":        typed(saveDoc),
	"close":       typed(closeDoc),
	"diagnostics": typed(diagnostics),
	"request":     typed(request),
	"notify":      typed(notify),
}

// typed adapts an operation on its own schema type.
func typed[T any](fn func(context.Context, *caseRun, *T) (output, error)) op {
	return func(ctx context.Context, c *caseRun, v any) (output, error) { return fn(ctx, c, v.(*T)) }
}

func (c *caseRun) do(ctx context.Context, name string, v any) (output, error) {
	if fn, ok := ops[name]; ok {
		return fn(ctx, c, v)
	}
	fn, ok := feature.Lookup(name)
	if !ok {
		return output{}, fmt.Errorf("lspdev cannot run the %s operation", name)
	}
	out, err := fn(ctx, c, v)
	c.refresh()
	return output{doc: out.Doc, result: out.Result}, err
}

var null = jsontext.Value("null")

// ensureOpen opens a document the case has not opened, as an editor
// would before asking about it.
func (c *caseRun) ensureOpen(ctx context.Context, doc string) (string, error) {
	uri := c.ws.uri(doc)
	if _, open := c.cl.Version(uri); open {
		return uri, nil
	}
	f, err := c.ws.fixture(doc)
	if err != nil {
		return "", err
	}
	return uri, c.cl.DidOpen(ctx, uri, languageID(doc), f.Text())
}

// languageID defaults to the file extension without its dot.
func languageID(doc string) string {
	ext := strings.TrimPrefix(path.Ext(doc), ".")
	if ext == "" {
		return "plaintext"
	}
	return ext
}

func openDoc(ctx context.Context, c *caseRun, o *schema.OpenOp) (output, error) {
	uri := c.ws.uri(o.Doc)
	if _, open := c.cl.Version(uri); open {
		return output{}, fmt.Errorf("%s is already open", o.Doc)
	}
	f, err := c.ws.fixture(o.Doc)
	if err != nil {
		return output{}, err
	}
	lang := o.LanguageID
	if lang == "" {
		lang = languageID(o.Doc)
	}
	return output{doc: o.Doc, result: null}, c.cl.DidOpen(ctx, uri, lang, f.Text())
}

// changeDoc sends the new text, or the edits in order. Edits are
// resolved one after another against the text the previous ones left,
// which is how the protocol applies content changes, and the document's
// markers move with the text.
func changeDoc(ctx context.Context, c *caseRun, o *schema.ChangeOp) (output, error) {
	uri, err := c.ensureOpen(ctx, o.Doc)
	if err != nil {
		return output{}, err
	}
	var changes []document.Change
	var next *fixture.Fixture
	if o.Text != nil {
		if next, err = fixture.Parse(c.vals.expand(*o.Text), fixture.Options{File: o.Doc, Delimiters: c.ws.delims}); err != nil {
			return output{}, err
		}
		changes = []document.Change{{Text: next.Text()}}
	} else {
		if next, err = c.ws.fixture(o.Doc); err != nil {
			return output{}, err
		}
		for i, e := range o.Edits {
			r, err := e.Range.Resolve(next, c.enc)
			if err != nil {
				return output{}, fmt.Errorf("edit %d: %s: %w", i, o.Doc, err)
			}
			text := c.vals.expand(e.Text)
			if next, err = next.Replace(r, c.enc, text); err != nil {
				return output{}, fmt.Errorf("edit %d: %w", i, err)
			}
			changes = append(changes, document.Change{Range: &r, Text: text})
		}
		if c.syncKind() == syncFull {
			changes = []document.Change{{Text: next.Text()}}
		}
	}
	c.ws.docs[o.Doc] = next
	return output{doc: o.Doc, result: null}, c.cl.DidChange(ctx, uri, changes...)
}

const (
	syncFull        = 1
	syncIncremental = 2
)

// syncKind is the server's TextDocumentSyncKind for changes.
func (c *caseRun) syncKind() int {
	switch s := c.caps["textDocumentSync"].(type) {
	case float64:
		return int(s)
	case map[string]any:
		if k, ok := s["change"].(float64); ok {
			return int(k)
		}
	}
	return syncIncremental
}

func saveDoc(ctx context.Context, c *caseRun, o *schema.DocOp) (output, error) {
	uri, err := c.ensureOpen(ctx, o.Doc)
	if err != nil {
		return output{}, err
	}
	include := false
	if s, ok := c.caps["textDocumentSync"].(map[string]any); ok {
		if save, ok := s["save"].(map[string]any); ok {
			include, _ = save["includeText"].(bool)
		}
	}
	return output{doc: o.Doc, result: null}, c.cl.DidSave(ctx, uri, include)
}

func closeDoc(ctx context.Context, c *caseRun, o *schema.DocOp) (output, error) {
	uri, err := c.ensureOpen(ctx, o.Doc)
	if err != nil {
		return output{}, err
	}
	return output{doc: o.Doc, result: null}, c.cl.DidClose(ctx, uri)
}

// diagnostics reads a document's diagnostics, as a list: pushed ones
// once they name the document's current version and stay unchanged for
// the settle period, or a pull. Without a mode, a server that offers
// pull diagnostics is pulled.
func diagnostics(ctx context.Context, c *caseRun, o *schema.DiagnosticsOp) (output, error) {
	uri, err := c.ensureOpen(ctx, o.Doc)
	if err != nil {
		return output{}, err
	}
	mode := o.Mode
	if mode == "" {
		mode = "push"
		if c.caps["diagnosticProvider"] != nil {
			mode = "pull"
		}
	}
	var e diagstore.Entry
	if mode == "pull" {
		e, err = c.cl.PullDiagnostics(ctx, uri)
	} else {
		settle := c.settle
		if o.Settle != "" {
			settle, _ = time.ParseDuration(o.Settle) // validated at load
		}
		version, _ := c.cl.Version(uri)
		e, err = c.cl.SettleDiagnostics(ctx, diagstore.SettleOptions{URI: uri, Version: &version, Quiet: settle})
		if nse, ok := errors.AsType[*diagstore.NotSettledError](err); ok {
			err = fmt.Errorf("no settled diagnostics for %s version %d: %s: %w", o.Doc, version, nse.Reason, nse.Err)
		}
	}
	if err != nil {
		return output{}, err
	}
	list := any(e.Diagnostics)
	if e.Diagnostics == nil {
		list = []any{}
	}
	b, err := json.Marshal(list)
	return output{doc: o.Doc, result: b}, err
}

// params expands a raw operation's params. Absent params stay absent: a
// nil params is sent as none.
func (c *caseRun) params(raw jsontext.Value) (any, error) {
	v, err := c.vals.expandJSON(raw)
	if err != nil || len(v) == 0 {
		return nil, err
	}
	return v, nil
}

func request(ctx context.Context, c *caseRun, o *schema.RawOp) (output, error) {
	p, err := c.params(o.Params)
	if err != nil {
		return output{}, err
	}
	res, err := c.cl.Request[jsontext.Value](ctx, o.Method, p)
	if len(res) == 0 {
		res = null
	}
	return output{result: res}, err
}

func notify(ctx context.Context, c *caseRun, o *schema.RawOp) (output, error) {
	p, err := c.params(o.Params)
	if err != nil {
		return output{}, err
	}
	return output{result: null}, c.cl.Notify(ctx, o.Method, p)
}

// refresh forgets the markers of every document an applied edit changed:
// they described the text before it. Later steps address those
// documents by explicit positions or text anchors.
func (c *caseRun) refresh() {
	for doc, f := range c.ws.docs {
		if text, ok := c.cl.Content(c.ws.uri(doc)); ok && text != f.Text() {
			c.ws.docs[doc] = fixture.Plain(text)
		}
	}
}
