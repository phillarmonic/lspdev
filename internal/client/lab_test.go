package client_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"runtime/pprof"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/clientprofile"
	"github.com/phillarmonic/lspdev/internal/document"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/protocol"
	"github.com/phillarmonic/lspdev/internal/protocol/lsp318"
	"github.com/phillarmonic/lspdev/internal/testkit"
	"github.com/phillarmonic/lspdev/internal/transport"
)

const (
	labURI = "file:///lab/main.lab"
	// labDoc uses z, which is never defined.
	labDoc = "let x = 1\nlet y = x + z\n"
)

// start launches the lab server and returns an unstarted client. The
// server lives as long as the test's context.
func start(t *testing.T, cfg client.Config, faults ...string) *client.Client {
	t.Helper()
	link, err := transport.Stdio(t.Context(), testkit.LabSpec(t, faults...))
	if err != nil {
		t.Fatal(err)
	}
	c, err := client.New(link, cfg)
	if err != nil {
		_ = link.Close(context.Background())
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

func timeout(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// eventually polls cond until it holds or the test's deadline passes.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFullLifecycle(t *testing.T) {
	var frames atomic.Int64
	c := start(t, client.Config{
		RootURI:  "file:///lab",
		Settings: jsontext.Value(`{"lab":{"strict":true}}`),
		Tap:      func(jsonrpc.Event) { frames.Add(1) },
	})
	ctx := timeout(t)
	if got := c.State(); got != client.StateUninitialized {
		t.Fatalf("state %s before initialize", got)
	}
	res, err := c.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.ServerInfo == nil || res.ServerInfo.Name != "lablsp" {
		t.Fatalf("serverInfo = %+v", res.ServerInfo)
	}
	if got := c.State(); got != client.StateInitialized {
		t.Fatalf("state %s after initialized", got)
	}
	if err = c.DidOpen(ctx, labURI, "lab", labDoc); err != nil {
		t.Fatal(err)
	}
	hover, err := c.Request[protocol.Nullable[lsp318.Hover]](ctx, "textDocument/hover", lsp318.HoverParams{
		TextDocument: lsp318.TextDocumentIdentifier{URI: labURI},
		Position:     lsp318.Position{Line: 1, Character: 8},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := hover.Get(); !ok {
		t.Fatal("no hover over x")
	}
	if err = c.DidChange(ctx, labURI, document.Change{
		Range: &document.Range{Start: document.Position{Line: 1, Character: 12}, End: document.Position{Line: 1, Character: 13}},
		Text:  "x",
	}); err != nil {
		t.Fatal(err)
	}
	if v, _ := c.Version(labURI); v != 2 {
		t.Fatalf("version after one change = %d", v)
	}
	if got, _ := c.Content(labURI); got != "let x = 1\nlet y = x + x\n" {
		t.Fatalf("content after change = %q", got)
	}
	if err = c.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if got := c.State(); got != client.StateShuttingDown {
		t.Fatalf("state %s after shutdown", got)
	}
	st, err := c.Exit(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Known || st.Code != 0 || st.Forced {
		t.Fatalf("exit status = %+v, want code 0", st)
	}
	if got := c.State(); got != client.StateExited {
		t.Fatalf("state %s after exit", got)
	}
	if n := frames.Load(); n < 8 {
		t.Fatalf("tap saw %d frames", n)
	}
}

func TestExitWithoutShutdownReportsCodeOne(t *testing.T) {
	c := start(t, client.Config{})
	ctx := timeout(t)
	if _, err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	st, err := c.Exit(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Known || st.Code != 1 {
		t.Fatalf("exit status = %+v, want code 1", st)
	}
}

func TestIllegalTransitions(t *testing.T) {
	c := start(t, client.Config{})
	ctx := timeout(t)
	var se *client.StateError
	if err := c.Shutdown(ctx); !errors.As(err, &se) || se.State != client.StateUninitialized {
		t.Fatalf("shutdown before initialize: %v", err)
	}
	if _, err := c.Request[jsontext.Value](ctx, "textDocument/hover", nil); !errors.As(err, &se) {
		t.Fatalf("request before initialize: %v", err)
	}
	if err := c.Initialized(ctx); !errors.As(err, &se) {
		t.Fatalf("initialized before initialize: %v", err)
	}
	if _, err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Initialize(ctx); !errors.As(err, &se) || se.State != client.StateInitialized {
		t.Fatalf("second initialize: %v", err)
	}
	if err := c.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.DidOpen(ctx, labURI, "lab", labDoc); !errors.As(err, &se) || se.State != client.StateShuttingDown {
		t.Fatalf("didOpen after shutdown: %v", err)
	}
	if _, err := c.Exit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exit(ctx); !errors.As(err, &se) || se.State != client.StateExited {
		t.Fatalf("second exit: %v", err)
	}
}

// TestServerRequests checks what the lab sends after initialized: a
// dynamic registration, a configuration read, and work-done progress.
func TestServerRequests(t *testing.T) {
	c := start(t, client.Config{
		Cell:     clientprofile.Cell{Profile: clientprofile.VSCode, Spec: "3.17"},
		Settings: jsontext.Value(`{"lab":{"strict":true}}`),
	})
	ctx := timeout(t)
	var configAnswer []byte
	stop := c.Observe(func(e jsonrpc.Event) {
		if e.Direction == jsonrpc.Outbound && e.Message != nil && e.Message.Kind() == jsonrpc.KindResponse &&
			bytes.Contains(e.Message.Result, []byte("strict")) {
			configAnswer = bytes.Clone(e.Message.Result)
		}
	})
	defer stop()
	if _, err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the watcher registration", func() bool { return len(c.Registrations()) == 1 })
	reg := c.Registrations()[0]
	if reg.ID != "lab-watch" || reg.Method != "workspace/didChangeWatchedFiles" || !bytes.Contains(reg.Options, []byte("**/*.lab")) {
		t.Fatalf("registration = %+v", reg)
	}
	eventually(t, "indexing progress to end", func() bool {
		ps := c.Progress()
		return len(ps) == 1 && ps[0].Ended
	})
	p := c.Progress()[0]
	if p.Token != "lab/index" || !p.Created || !p.Begun || p.Title != "Indexing" || p.Reports != 3 || p.Message != "done" {
		t.Fatalf("progress = %+v", p)
	}
	if string(configAnswer) != `[{"strict":true}]` {
		t.Fatalf("configuration answer = %s", configAnswer)
	}
}

// TestMinimalProfileGetsNoServerRequests checks the other side: a client
// that advertises nothing is sent nothing.
func TestMinimalProfileGetsNoServerRequests(t *testing.T) {
	c := start(t, client.Config{Cell: clientprofile.Cell{Profile: clientprofile.Minimal, Spec: "3.17"}})
	ctx := timeout(t)
	if _, err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exit(ctx); err != nil {
		t.Fatal(err)
	}
	if regs := c.Registrations(); len(regs) != 0 {
		t.Fatalf("registrations = %+v", regs)
	}
	if ps := c.Progress(); len(ps) != 0 {
		t.Fatalf("progress = %+v", ps)
	}
}

func TestApplyEditUpdatesOpenDocuments(t *testing.T) {
	c := start(t, client.Config{})
	ctx := timeout(t)
	if _, err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.DidOpen(ctx, labURI, "lab", labDoc); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Request[jsontext.Value](ctx, "workspace/executeCommand", lsp318.ExecuteCommandParams{
		Command: "lab.defineAll", Arguments: []lsp318.LSPAny{jsontext.Value(`"` + labURI + `"`)},
	}); err != nil {
		t.Fatal(err)
	}
	edits := c.AppliedEdits()
	if len(edits) != 1 || !edits[0].Applied {
		t.Fatalf("applied edits = %+v", edits)
	}
	got, _ := c.Content(labURI)
	if !strings.Contains(got, "let z") {
		t.Fatalf("content after applyEdit = %q", got)
	}
	if v, _ := c.Version(labURI); v != 2 {
		t.Fatalf("version after applyEdit = %d", v)
	}
}

func TestEncodingFollowsTheServer(t *testing.T) {
	for _, tt := range []struct {
		profile string
		want    document.Encoding
	}{{clientprofile.Neovim, document.UTF8}, {clientprofile.VSCode, document.UTF16}} {
		t.Run(tt.profile, func(t *testing.T) {
			c := start(t, client.Config{Cell: clientprofile.Cell{Profile: tt.profile, Spec: "3.17"}})
			if _, err := c.Start(timeout(t)); err != nil {
				t.Fatal(err)
			}
			if got := c.Encoding(); got != tt.want {
				t.Fatalf("encoding = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestOverridesReachTheServer(t *testing.T) {
	var sent []byte
	c := start(t, client.Config{
		Cell:      clientprofile.Cell{Profile: clientprofile.Neovim, Spec: "3.17"},
		Overrides: []jsontext.Value{jsontext.Value(`{"general":{"positionEncodings":["utf-32"]},"textDocument":{"lspdevProbe":true}}`)},
		Tap: func(e jsonrpc.Event) {
			if e.Direction == jsonrpc.Outbound && e.Message != nil && e.Message.Method == "initialize" {
				sent = bytes.Clone(e.Raw)
			}
		},
	})
	if _, err := c.Start(timeout(t)); err != nil {
		t.Fatal(err)
	}
	if c.Encoding() != document.UTF32 {
		t.Fatalf("encoding = %s", c.Encoding())
	}
	if !bytes.Contains(sent, []byte(`"lspdevProbe":true`)) {
		t.Fatalf("initialize did not carry the unknown override: %s", sent)
	}
}

func TestBadOverrideFailsBeforeLaunchingRequests(t *testing.T) {
	link, err := transport.Stdio(t.Context(), testkit.LabSpec(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = link.Close(context.Background()) }()
	_, err = client.New(link, client.Config{Overrides: []jsontext.Value{jsontext.Value(`{"general":{"positionEncodings":"utf-8"}}`)}})
	if _, ok := errors.AsType[*clientprofile.InvalidError](err); !ok {
		t.Fatalf("err = %v, want *clientprofile.InvalidError", err)
	}
}

// TestNoGoroutineLeaks runs a full session and asks the goroutineleak
// profile for goroutines of the client or the connection that can never
// finish.
func TestNoGoroutineLeaks(t *testing.T) {
	c := start(t, client.Config{})
	ctx := timeout(t)
	if _, err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.DidOpen(ctx, labURI, "lab", labDoc); err != nil {
		t.Fatal(err)
	}
	if err := c.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exit(ctx); err != nil {
		t.Fatal(err)
	}
	profile := pprof.Lookup("goroutineleak")
	if profile == nil {
		t.Skip("goroutineleak profile unavailable")
	}
	var buf bytes.Buffer
	if err := profile.WriteTo(&buf, 1); err != nil {
		t.Fatal(err)
	}
	ours := []string{"lspdev/internal/client", "lspdev/internal/jsonrpc", "lspdev/internal/transport", "lspdev/internal/process"}
	for block := range strings.SplitSeq(buf.String(), "\n\n") {
		if slices.ContainsFunc(ours, func(p string) bool { return strings.Contains(block, p) }) {
			t.Errorf("leaked goroutine:\n%s", block)
		}
	}
}
