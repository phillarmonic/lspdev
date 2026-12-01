// Package record2scenario turns a recording into a scenario suite that
// `lspdev test` runs: the documents the editor opened become workspace
// fixtures, every message the editor sent becomes a step that sends it
// again, and every answer the server gave becomes the assertion the step
// checks, with the values servers may change between runs left out.
package record2scenario

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/phillarmonic/lspdev/internal/jsonpath"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/scenario/suitefile"
	"github.com/phillarmonic/lspdev/internal/trace"
)

// SuiteFile is the suite's name inside the output directory, and
// WorkspaceDir the directory its fixtures go in.
const (
	SuiteFile    = "suite.yaml"
	WorkspaceDir = "workspace"
)

// Options say what the recording cannot: which server to run and as
// which client.
type Options struct {
	// Name names the suite; empty uses the recording's run id.
	Name string
	// Profile, TCP, or Command is the suite's target. With none set, the
	// recording header's server command is used.
	Profile string
	TCP     string
	// Spec and Client default to the recording header's, then to 3.17
	// and vscode.
	Spec    string
	Client  string
	Command []string
}

// Result is a converted suite: the suite document and its fixtures, by
// path relative to the output directory.
type Result struct {
	Files map[string][]byte
	// Skipped says which recorded messages have no step, and why.
	Skipped []string
	Steps   int
}

// Convert builds the suite. Messages the runner sends itself (the
// lifecycle and cancellations), the editor's answers to the server's
// requests, and requests that were never answered get no step.
func Convert(rec *trace.Recording, opts Options) (*Result, error) {
	sess, err := trace.Exchanges(rec)
	if err != nil {
		return nil, err
	}
	c := &converter{root: sess.Root, res: &Result{Files: map[string][]byte{}}}
	if err = c.fixtures(sess); err != nil {
		return nil, err
	}
	var steps []any
	for _, x := range sess.Sent {
		st, why := c.step(x)
		if why != "" {
			c.res.Skipped = append(c.res.Skipped, fmt.Sprintf("message %d (%s): %s", x.Seq, x.Message.Method, why))
			continue
		}
		steps = append(steps, st)
	}
	if len(steps) == 0 {
		return nil, errors.New("the recording has no message a step can send")
	}
	c.res.Steps = len(steps)
	doc, err := c.suite(rec, opts, steps)
	if err != nil {
		return nil, err
	}
	c.res.Files[SuiteFile] = doc
	return c.res, nil
}

type converter struct {
	res *Result
	// root is the recorded workspace root URI; fixtures and the
	// ${root_uri} rewrite are relative to it.
	root string
	// texts are the fixture texts, to choose marker delimiters they do
	// not contain.
	texts []string
}

// lifecycle are the messages the runner sends around every case.
var lifecycle = []string{"initialize", "initialized", "shutdown", "exit"}

func (c *converter) step(x trace.Exchange) (suitefile.Map, string) {
	m := x.Message
	switch {
	case slices.Contains(lifecycle, m.Method):
		return nil, "the runner sends it"
	case m.Method == "$/cancelRequest":
		return nil, "cancellations are not replayed"
	case m.Kind() == jsonrpc.KindRequest && x.Response == nil:
		return nil, "the server never answered it"
	}
	params, err := c.value(m.Params)
	if err != nil {
		return nil, "its params are not JSON"
	}
	op := suitefile.Map{{K: "method", V: m.Method}}
	if params != nil {
		op = append(op, suitefile.KV{K: "params", V: params})
	}
	if m.Kind() == jsonrpc.KindNotification {
		return suitefile.Map{{K: "notify", V: op}}, ""
	}
	st := suitefile.Map{{K: "request", V: op}}
	if e := x.Response.Error; e != nil {
		return append(st, suitefile.KV{K: "expect_error", V: suitefile.Map{{K: "code", V: e.Code}}}), ""
	}
	result, err := c.value(x.Response.Result)
	if err != nil {
		return nil, "its answer is not JSON"
	}
	eq := suitefile.Map{{K: "equals", V: result}}
	if ig := ignored(result); len(ig) > 0 {
		eq = append(eq, suitefile.KV{K: "ignore", V: ig})
	}
	return append(st, suitefile.KV{K: "assert", V: []any{eq}}), ""
}

// value decodes a recorded value and writes it as the suite must: a
// literal "${" escaped, and the recorded root replaced by ${root_uri}.
func (c *converter) value(raw []byte) (any, error) {
	v, err := trace.Decode(raw)
	if err != nil {
		return nil, err
	}
	v = trace.MapStrings(v, func(s string) string { return strings.ReplaceAll(s, "${", "$${") })
	return trace.Rebase(v, c.root, "${root_uri}"), nil
}

// ignored lists the volatile paths that name something in v.
func ignored(v any) []any {
	var out []any
	for _, p := range trace.Volatile {
		if jp, err := jsonpath.Parse(p); err == nil && len(jp.Select(v)) > 0 {
			out = append(out, p)
		}
	}
	return out
}

// fixtures snapshots the first text of every document opened under the
// root into the workspace.
func (c *converter) fixtures(sess *trace.Session) error {
	if c.root == "" {
		return nil
	}
	for _, x := range sess.Sent {
		if x.Message.Method != "textDocument/didOpen" {
			continue
		}
		v, err := trace.Decode(x.Message.Params)
		if err != nil {
			continue
		}
		td, _ := v.(map[string]any)["textDocument"].(map[string]any)
		uri, _ := td["uri"].(string)
		text, _ := td["text"].(string)
		rel, ok := c.relative(uri)
		if !ok {
			continue
		}
		key := WorkspaceDir + "/" + rel
		if _, seen := c.res.Files[key]; seen {
			continue
		}
		c.res.Files[key] = []byte(text)
		c.texts = append(c.texts, text)
	}
	return nil
}

// relative turns a document URI under the root into a clean relative
// path, or reports false.
func (c *converter) relative(uri string) (string, bool) {
	rest, ok := strings.CutPrefix(uri, c.root+"/")
	if !ok {
		return "", false
	}
	p, err := url.PathUnescape(rest)
	if err != nil || p == "" {
		return "", false
	}
	p = path.Clean(p)
	if p == "." || p == ".." || strings.HasPrefix(p, "../") || path.IsAbs(p) {
		return "", false
	}
	return p, true
}
