// Package ops turns scenario steps into LSP requests: one adapter per
// feature family, each mapping a step's fields and position references to
// the params the metaModel defines. The runner owns the document
// lifecycle steps; everything that asks the server a question is here.
package ops

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"slices"

	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/probe"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

// Env is what an adapter needs from the running case.
type Env interface {
	Client() *client.Client
	// Planner knows which methods the server's capabilities advertise.
	Planner() *probe.Planner
	// Spec is the LSP version the case runs against, and Profile the
	// client profile.
	Spec() string
	Profile() string
	Encoding() document.Encoding
	// Open opens the document if the case has not, and returns its URI.
	Open(ctx context.Context, doc string) (string, error)
	Position(doc string, ref schema.PositionRef) (document.Position, error)
	Range(doc string, ref schema.RangeRef) (document.Range, error)
	// Text is the document's current text.
	Text(doc string) (string, error)
	// Expand expands ${...} references in a JSON value.
	Expand(raw jsontext.Value) (jsontext.Value, error)
}

// Output is what a step's captures and assertions see.
type Output struct {
	// Doc is the document the operation named, if any.
	Doc    string
	Result jsontext.Value
}

// Func runs one operation. A JSON-RPC error answer comes back as a
// *jsonrpc.ResponseError; a *CapabilityError means the server never
// offered the method.
type Func func(ctx context.Context, env Env, op any) (Output, error)

var registry = map[string]Func{}

func register[T any](name string, fn func(context.Context, Env, *T) (Output, error)) {
	if _, dup := registry[name]; dup {
		panic("ops: " + name + " registered twice")
	}
	registry[name] = func(ctx context.Context, env Env, v any) (Output, error) { return fn(ctx, env, v.(*T)) }
}

// Lookup returns the adapter for a step operation.
func Lookup(name string) (Func, bool) {
	fn, ok := registry[name]
	return fn, ok
}

// Names lists the operations this package runs, sorted.
func Names() []string {
	out := make([]string, 0, len(registry))
	for n := range registry {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// CapabilityError is a step asking for a method the server's
// capabilities do not advertise, statically or by registration.
type CapabilityError struct {
	Method string
	// Capability is the ServerCapabilities path that would advertise the
	// method, or empty when the method does not exist in this LSP version.
	Capability string
	Spec       string
	// Detail adds what else was missing, such as a command name.
	Detail string
}

func (e *CapabilityError) Error() string {
	switch {
	case e.Detail != "":
		return fmt.Sprintf("the server cannot run %s: %s", e.Method, e.Detail)
	case e.Capability == "":
		return fmt.Sprintf("%s does not exist in LSP %s", e.Method, e.Spec)
	}
	return fmt.Sprintf("the server does not advertise %s: capabilities.%s is not set, and no registration added it", e.Method, e.Capability)
}

// require fails unless the server offers method, in its initialize
// capabilities or by a registration since.
func require(env Env, method string) error {
	if env.Planner().Advertises(method) {
		return nil
	}
	for _, r := range env.Client().Registrations() {
		if r.Method == method {
			return nil
		}
	}
	return &CapabilityError{Method: method, Capability: env.Planner().Gate(method), Spec: env.Spec()}
}

// send checks the server offers method, then sends it with the progress
// tokens the method's params accept: a partial result token when its
// partial results are lists, and a work-done token.
func send(ctx context.Context, env Env, method string, params map[string]any) (jsontext.Value, error) {
	if err := require(env, method); err != nil {
		return nil, err
	}
	opts := streamOptions(env.Spec(), method)
	res, err := env.Client().RequestStreamed(ctx, method, params, opts)
	if len(res.Result) == 0 {
		res.Result = jsontext.Value("null")
	}
	return res.Result, err
}

// textDocument is the TextDocumentIdentifier of an open document.
func textDocument(ctx context.Context, env Env, doc string) (map[string]any, error) {
	uri, err := env.Open(ctx, doc)
	if err != nil {
		return nil, err
	}
	return map[string]any{"uri": uri}, nil
}

// at builds TextDocumentPositionParams.
func at(ctx context.Context, env Env, doc string, ref schema.PositionRef) (map[string]any, error) {
	td, err := textDocument(ctx, env, doc)
	if err != nil {
		return nil, err
	}
	p, err := env.Position(doc, ref)
	if err != nil {
		return nil, err
	}
	return map[string]any{"textDocument": td, "position": position(p)}, nil
}

func position(p document.Position) map[string]any {
	return map[string]any{"line": p.Line, "character": p.Character}
}

func rangeOf(r document.Range) map[string]any {
	return map[string]any{"start": position(r.Start), "end": position(r.End)}
}

// wholeDocument is the range from the start to the end of the text.
func wholeDocument(env Env, doc string) (document.Range, error) {
	text, err := env.Text(doc)
	if err != nil {
		return document.Range{}, err
	}
	end, err := document.NewText(text).Position(len(text), env.Encoding())
	return document.Range{End: end}, err
}

// Failure is a step that cannot succeed on what the server answered,
// such as a select that matches no code action. Like a CapabilityError,
// it fails the step rather than ending the session.
type Failure struct{ Msg string }

func (e *Failure) Error() string { return e.Msg }

// StepFailure marks errors that fail a step without breaking the session.
func (*Failure) StepFailure() {}

// StepFailure marks errors that fail a step without breaking the session.
func (*CapabilityError) StepFailure() {}
