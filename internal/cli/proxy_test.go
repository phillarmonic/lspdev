package cli_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/cli"
	"github.com/phillarmonic/lspdev/internal/client"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/testkit"
	"github.com/phillarmonic/lspdev/internal/trace"
)

// TestProxyCommand plays an editor that launched `lspdev proxy` as its
// server, with the lab behind it.
func TestProxyCommand(t *testing.T) {
	dir := t.TempDir()
	rec, rep := filepath.Join(dir, "session.jsonl"), filepath.Join(dir, "violations.jsonl")
	argv := append([]string{"--record", rec, "--report", rep, "--redact", "--"}, testkit.LabSpec(t, "semantic.hover-range-elsewhere").Argv...)
	var stderr bytes.Buffer
	var runErr error
	editor := session.Target{Spec: "3.17", Client: "vscode", Serve: func(ctx context.Context, stream io.ReadWriteCloser) error {
		runErr = cli.RunProxy(&cli.Env{Stdin: stream, Stdout: stream, Stderr: &stderr, Args: argv})
		return nil
	}}
	ctx := t.Context()
	s, err := session.Open(ctx, editor, client.Config{})
	if err != nil {
		t.Fatal(err)
	}
	uri := "file:///w/main.lab"
	if err = s.Client.DidOpen(ctx, uri, "lab", "let x = 1\nlet y = x + z\n"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Client.Request[any](ctx, "textDocument/hover", map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 1, "character": 8},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if runErr != nil {
		t.Fatalf("proxy: %v\n%s", runErr, stderr.String())
	}
	if !strings.Contains(stderr.String(), "lspdev proxy: ") || !strings.Contains(stderr.String(), "1 info; recorded") {
		t.Fatalf("stderr %q", stderr.String())
	}
	f, err := os.Open(rec)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	r, err := trace.Read(f)
	if err != nil || !r.Header.Redacted || len(r.Entries) < 10 {
		t.Fatalf("recording: %v, %+v", err, r)
	}
	b, err := os.ReadFile(rep)
	if err != nil || !bytes.Contains(b, []byte(`"rule":"LSP-SEM-008"`)) {
		t.Fatalf("report %q, %v", b, err)
	}
}

func TestProxyUsageNeverTouchesStdout(t *testing.T) {
	for _, args := range [][]string{{"--spec", "9"}, {}, {"positional"}, {"--tcp", "x:1", "--listen"}} {
		var stdout, stderr bytes.Buffer
		err := cli.RunProxy(&cli.Env{Stdin: io.NopCloser(strings.NewReader("")), Stdout: &stdout, Stderr: &stderr, Args: args, Global: cli.Global{Format: cli.FormatJSON}})
		if errclass.ExitCode(err) != errclass.ExitUsage || !errclass.IsRendered(err) || stdout.Len() != 0 {
			t.Errorf("%v: %v, stdout %q", args, err, stdout.String())
		}
	}
}
