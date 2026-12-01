package check

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/conformance/engine"
	"github.com/phillarmonic/lspdev/internal/diagstore"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/probe"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
	"github.com/phillarmonic/lspdev/internal/workspace"
)

// settleCap bounds the wait for the first diagnostics of all files, so a
// server that never publishes costs at most this much.
const settleCap = 2 * time.Second

// runCell checks one cell. Only a usage error, such as an unknown LSP
// version, is returned; everything the server does wrong lands in the
// cell, so the other cells still run.
func runCell(ctx context.Context, t session.Target, cell clientprofile.Cell, files []file, opts Options) (*Cell, error) {
	eng, err := engine.New(engine.Options{Version: cell.Spec, Allow: opts.Allow, Strict: opts.Strict})
	if err != nil {
		return nil, err
	}
	t.Spec, t.Client = cell.Spec, cell.Profile
	c := &Cell{Spec: cell.Spec, Client: cell.Profile, Coverage: []probe.Use{}, Actions: []Action{}, Files: []string{}}
	for _, f := range files {
		c.Files = append(c.Files, f.Path)
	}
	s, err := session.Open(ctx, t, client.Config{Tap: eng.Tap()})
	if err != nil {
		c.err, c.Error, c.Report = err, err.Error(), eng.Report()
		return c, nil //nolint:nilerr // the cell carries the error, so the other cells still run
	}
	r := &cellRun{cell: c, cl: s.Client, files: files, opts: opts, tally: map[string]probe.Tally{}, seen: map[string]bool{}}
	if err := r.run(ctx); err != nil {
		c.err, c.Error = err, err.Error()
		s.Abort(ctx)
	} else {
		st, err := s.Close(ctx)
		if st.Known {
			eng.ObserveExit(st.Code)
		}
		if err != nil {
			c.err, c.Error = err, err.Error()
		}
	}
	if r.planner != nil {
		c.Coverage = r.planner.Coverage(r.tally)
	}
	c.Report = eng.Report()
	return c, nil
}

// cellRun is one session's probing.
type cellRun struct {
	cl      *client.Client
	planner *probe.Planner
	cell    *Cell
	tally   map[string]probe.Tally
	// seen dedupes follow-ups and commands.
	seen  map[string]bool
	enc   document.Encoding
	files []file
	opts  Options
}

func (r *cellRun) run(ctx context.Context) error {
	cl := r.cl
	r.enc = cl.Encoding()
	r.cell.Encoding = string(r.enc)
	if info := cl.InitializeResult().ServerInfo; info != nil {
		r.cell.Server = &ServerInfo{Name: info.Name}
		if info.Version != nil {
			r.cell.Server.Version = *info.Version
		}
	}
	var err error
	if r.planner, err = probe.NewPlanner(serverCapabilities(cl.RawInitializeResult()), r.cell.Spec, r.enc); err != nil {
		return errclass.Internal{Err: err}
	}
	for _, f := range r.files {
		if err := cl.DidOpen(ctx, f.URI, f.Language, f.Text); err != nil {
			return session.Classify(err, cl.Link().Process())
		}
		r.notified("textDocument/didOpen")
	}
	if err := r.settle(ctx); err != nil {
		return err
	}
	for _, f := range r.files {
		text := document.NewText(f.Text)
		doc := probe.Doc{
			URI:         f.URI,
			Text:        text,
			Samples:     probe.Samples(text, r.enc, probe.SampleOptions{Markers: f.markerPositions(r.enc), Identifiers: r.opts.Identifiers, Seed: r.opts.Seed}),
			Diagnostics: r.diagnostics(f.URI),
		}
		if err := r.send(ctx, r.planner.Document(doc)); err != nil {
			return err
		}
	}
	if err := r.send(ctx, r.planner.Workspace()); err != nil {
		return err
	}
	return r.sync(ctx)
}

// settle waits, within settleCap, for each file's first diagnostics, so
// code actions can be asked about them.
func (r *cellRun) settle(ctx context.Context) error {
	sctx, cancel := context.WithTimeout(ctx, settleCap+r.opts.Quiet)
	defer cancel()
	one := int32(1)
	for _, f := range r.files {
		_, err := r.cl.SettleDiagnostics(sctx, diagstore.SettleOptions{URI: f.URI, Version: &one, Quiet: r.opts.Quiet})
		if ctx.Err() != nil {
			return errclass.Incomplete{Err: fmt.Errorf("waiting for diagnostics: %w", ctx.Err())}
		}
		if err != nil {
			if _, ok := errors.AsType[*diagstore.NotSettledError](err); !ok {
				return session.Classify(err, r.cl.Link().Process())
			}
		}
	}
	return nil
}

// diagnostics returns a file's pushed diagnostics as plain maps.
func (r *cellRun) diagnostics(uri string) []map[string]any {
	e, ok := r.cl.Diagnostics().Get(uri)
	if !ok {
		return nil
	}
	var out []map[string]any
	if b, err := json.Marshal(e.Diagnostics); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

// send runs probes in order, each followed at once by its follow-ups.
func (r *cellRun) send(ctx context.Context, queue []probe.Probe) error {
	for len(queue) > 0 {
		pr := queue[0]
		queue = queue[1:]
		res, ok, err := r.request(ctx, pr)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		var next []probe.Probe
		for _, f := range r.planner.FollowUps(pr, res) {
			if !r.once(f.Method, pr.URI, followKey(f)) {
				next = append(next, f)
			}
		}
		if pr.Method == "textDocument/codeAction" || pr.Method == "codeAction/resolve" {
			next = append(next, r.actions(pr, res)...)
		}
		queue = append(next, queue...)
	}
	return nil
}

// followKey is what makes two follow-ups the same request: resolving the
// first item is done once per document and method, a code action once
// per title and kind.
func followKey(f probe.Probe) string {
	if f.Method == "codeAction/resolve" {
		m, _ := f.Params.(map[string]any)
		return fmt.Sprint(m["title"], m["kind"])
	}
	return ""
}

// once reports whether the key was seen, and marks it.
func (r *cellRun) once(parts ...string) bool {
	k := fmt.Sprint(parts)
	if r.seen[k] {
		return true
	}
	r.seen[k] = true
	return false
}

// request sends one probe. ok is false when the server answered with an
// error or did not answer in time; err is set only when the session
// cannot go on.
func (r *cellRun) request(ctx context.Context, pr probe.Probe) (jsontext.Value, bool, error) {
	rctx, cancel := context.WithTimeout(ctx, r.opts.RequestTimeout)
	res, err := r.cl.Request[jsontext.Value](rctx, pr.Method, pr.Params)
	cancel()
	t := r.tally[pr.Method]
	t.Sent++
	r.cell.Requests++
	defer func() { r.tally[pr.Method] = t }()
	if err == nil {
		return res, true, nil
	}
	t.Failed++
	if ctx.Err() != nil {
		return nil, false, errclass.Incomplete{Err: fmt.Errorf("%s: %w", pr.Method, ctx.Err())}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		r.cell.Timeouts++
		return nil, false, nil
	}
	if _, answered := errors.AsType[*jsonrpc.ResponseError](err); answered {
		return nil, false, nil
	}
	return nil, false, session.Classify(err, r.cl.Link().Process())
}

// actions applies the code actions in a codeAction or codeAction/resolve
// result to a sandbox copy of the open files, and plans the commands
// they carry. Actions left for codeAction/resolve are applied when their
// resolved form arrives.
func (r *cellRun) actions(pr probe.Probe, res jsontext.Value) []probe.Probe {
	var items []map[string]any
	if pr.Method == "codeAction/resolve" {
		var one map[string]any
		if json.Unmarshal(res, &one) == nil && one != nil {
			items = append(items, one)
		}
	} else {
		_ = json.Unmarshal(res, &items)
	}
	var commands []probe.Probe
	for _, item := range items {
		command := item
		if probe.IsCodeAction(item) {
			if pr.Method == "textDocument/codeAction" && probe.NeedsResolve(item) && r.planner.Advertises("codeAction/resolve") {
				continue
			}
			if item["edit"] != nil {
				r.apply(item, pr.URI)
			}
			command, _ = item["command"].(map[string]any)
		}
		if p, ok := r.command(command, pr.URI); ok {
			commands = append(commands, p)
		}
	}
	return commands
}

// command plans one workspace/executeCommand, for a command the server
// lists, once per command and arguments.
func (r *cellRun) command(c map[string]any, uri string) (probe.Probe, bool) {
	name, _ := c["command"].(string)
	if name == "" || r.opts.NoCommands || !r.planner.Advertises("workspace/executeCommand") || !slices.Contains(r.planner.Commands(), name) {
		return probe.Probe{}, false
	}
	params := map[string]any{"command": name}
	if args, ok := c["arguments"]; ok {
		params["arguments"] = args
	}
	if r.once("command", fmt.Sprint(params)) {
		return probe.Probe{}, false
	}
	return probe.Probe{Method: "workspace/executeCommand", URI: uri, Params: params}, true
}

// apply applies one action's edit to a fresh copy of the open files, as
// the client has them now. Nothing reaches the server or the disk.
func (r *cellRun) apply(item map[string]any, uri string) {
	a := Action{URI: uri}
	a.Title, _ = item["title"].(string)
	a.Kind, _ = item["kind"].(string)
	defer func() { r.cell.Actions = append(r.cell.Actions, a) }()
	var edit lsp318.WorkspaceEdit
	b, err := json.Marshal(item["edit"])
	if err == nil {
		err = json.Unmarshal(b, &edit)
	}
	if err != nil {
		a.Refused = "the edit is not a WorkspaceEdit: " + err.Error()
		return
	}
	ws := workspace.New(r.enc)
	for _, f := range r.files {
		content, ok := r.cl.Content(f.URI)
		version, _ := r.cl.Version(f.URI)
		if ok {
			ws.Open(f.URI, f.Language, version, content)
		}
	}
	res, err := ws.Apply(&edit)
	if err != nil {
		a.Refused = err.Error()
		return
	}
	a.Applied, a.Changed = true, res.Changed
}

// sync ends the session's document traffic as an editor would: a change,
// a save, and a close for every file, each only where the server asked
// for it.
func (r *cellRun) sync(ctx context.Context) error {
	cl := r.cl
	for _, f := range r.files {
		var err error
		if r.planner.SyncsChanges() {
			text, _ := cl.Content(f.URI)
			err = cl.DidChange(ctx, f.URI, document.Change{Text: text})
			r.notified("textDocument/didChange")
		}
		if err == nil && r.planner.Advertises("textDocument/willSave") {
			err = cl.Notify(ctx, "textDocument/willSave", map[string]any{"textDocument": map[string]any{"uri": f.URI}, "reason": 1})
			r.notified("textDocument/willSave")
		}
		if err == nil && r.planner.Advertises("textDocument/didSave") {
			err = cl.DidSave(ctx, f.URI, r.planner.SaveIncludesText())
			r.notified("textDocument/didSave")
		}
		if err == nil {
			err = cl.DidClose(ctx, f.URI)
			r.notified("textDocument/didClose")
		}
		if err != nil {
			return session.Classify(err, cl.Link().Process())
		}
	}
	return nil
}

// notified counts a notification for coverage.
func (r *cellRun) notified(method string) {
	t := r.tally[method]
	t.Sent++
	r.tally[method] = t
}

// serverCapabilities pulls the capabilities object out of the raw
// initialize result.
func serverCapabilities(raw jsontext.Value) jsontext.Value {
	var res struct {
		Capabilities jsontext.Value `json:"capabilities"`
	}
	_ = json.Unmarshal(raw, &res)
	return res.Capabilities
}
