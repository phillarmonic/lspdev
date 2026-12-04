package process

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/errclass"
)

func TestMergeEnvOverridesAndSorts(t *testing.T) {
	got := mergeEnv(Spec{ClearEnv: true, Env: map[string]string{"B": "2", "A": "1"}})
	if strings.Join(got, ",") != "A=1,B=2" {
		t.Fatalf("got %q", got)
	}
}

func TestStartRejectsEmptyArgv(t *testing.T) {
	for _, argv := range [][]string{nil, {" "}} {
		_, err := Start(t.Context(), Spec{Argv: argv})
		if errclass.ExitCode(err) != errclass.ExitUsage {
			t.Fatalf("argv %q: exit %d, err %v", argv, errclass.ExitCode(err), err)
		}
	}
}

func TestStartMissingCommandIsUsage(t *testing.T) {
	_, err := Start(t.Context(), Spec{Argv: []string{"lspdev-no-such-server-binary"}})
	if errclass.ExitCode(err) != errclass.ExitUsage {
		t.Fatalf("exit %d, err %v", errclass.ExitCode(err), err)
	}
}

// A relative argv entry that does not exist names the directory lspdev
// looked in, so a suite's target.cwd is never a guess.
func TestStartFailureNamesTheWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	_, err := Start(t.Context(), Spec{Argv: []string{"./no-such-server"}, Dir: dir})
	if errclass.ExitCode(err) != errclass.ExitConnection || !strings.Contains(err.Error(), dir) {
		t.Fatalf("exit %d, err %v", errclass.ExitCode(err), err)
	}
	// A relative cwd reports where it resolved to, not ".".
	_, err = Start(t.Context(), Spec{Argv: []string{"./no-such-server"}, Dir: "."})
	wd, werr := os.Getwd()
	if werr != nil {
		t.Fatal(werr)
	}
	if !strings.Contains(err.Error(), wd) {
		t.Fatalf("relative cwd: %v", err)
	}
}

func TestCwd(t *testing.T) {
	dir := t.TempDir()
	spec := helperSpec(t, "cwd")
	spec.Dir = dir
	p := startHelper(t, spec)
	var got struct {
		Cwd string `json:"cwd"`
	}
	readJSONLine(t, p.Stdout(), &got)
	want, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	have, err := os.Stat(got.Cwd)
	if err != nil {
		t.Fatal(err)
	}
	// Compare file identity: macOS and Windows may report another spelling.
	if !os.SameFile(want, have) {
		t.Fatalf("cwd %q, want %q", got.Cwd, dir)
	}
}

func TestEnvOverrideAndPathWithSpaces(t *testing.T) {
	spec := helperSpec(t, "env")
	data, err := os.ReadFile(spec.Argv[0])
	if err != nil {
		t.Fatal(err)
	}
	spaced := filepath.Join(t.TempDir(), "dir with spaces", "helper bin"+filepath.Ext(spec.Argv[0]))
	if err := os.MkdirAll(filepath.Dir(spaced), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spaced, data, 0o750); err != nil {
		t.Fatal(err)
	}
	spec.Argv = []string{spaced}
	spec.Env["LSPDEV_HELPER_KEY"] = "LSPDEV_CUSTOM"
	spec.Env["LSPDEV_CUSTOM"] = "from-spec"
	p := startHelper(t, spec)
	var got struct {
		Value string `json:"value"`
	}
	readJSONLine(t, p.Stdout(), &got)
	if got.Value != "from-spec" {
		t.Fatalf("value %q", got.Value)
	}
}

func TestGracefulCloseOnStdinEOF(t *testing.T) {
	p := startHelper(t, helperSpec(t, "drain"))
	if err := p.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p.Forced() || p.ExitCode() != 0 {
		t.Fatalf("forced %v, exit %d", p.Forced(), p.ExitCode())
	}
}

func TestStderrKeepsTailAndNeverBlocksStdout(t *testing.T) {
	spec := helperSpec(t, "stderr-flood")
	spec.StderrLimit = 64
	var tee bytes.Buffer
	spec.StderrTee = &tee
	p := startHelper(t, spec)
	var got struct {
		OK bool `json:"ok"`
	}
	readJSONLine(t, p.Stdout(), &got)
	if err := p.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if tail := p.Stderr(); len(tail) != 64 || !strings.HasSuffix(tail, "TAIL") {
		t.Fatalf("tail %q", tail)
	}
	if p.StderrDropped() != int64(1<<20+4-64) {
		t.Fatalf("dropped %d", p.StderrDropped())
	}
	if tee.Len() != 1<<20+4 {
		t.Fatalf("tee saw %d bytes", tee.Len())
	}
}

func TestEarlyExitIsConnectionWithStderr(t *testing.T) {
	p := startHelper(t, helperSpec(t, "early-exit"))
	err := p.Wait()
	if errclass.ExitCode(err) != errclass.ExitConnection {
		t.Fatalf("exit %d, err %v", errclass.ExitCode(err), err)
	}
	perr, ok := errors.AsType[*Error](err)
	if !ok || perr.Stderr != "boom: missing config" || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err %v", err)
	}
	if p.ExitCode() != 3 {
		t.Fatalf("exit code %d", p.ExitCode())
	}
}

func TestStdoutDrainsAfterExit(t *testing.T) {
	p := startHelper(t, helperSpec(t, "last-words"))
	out, err := io.ReadAll(p.Stdout())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(out, []byte("\nEND\n")) || len(out) != 256<<10+5 {
		t.Fatalf("read %d bytes", len(out))
	}
}

func TestCloseEscalatesToKill(t *testing.T) {
	spec := helperSpec(t, "ignore-term")
	spec.GracePeriod = 100 * time.Millisecond
	p := startHelper(t, spec)
	var ready struct {
		PID int `json:"pid"`
	}
	readJSONLine(t, p.Stdout(), &ready)
	start := time.Now()
	_ = p.Close(t.Context())
	if !p.Forced() {
		t.Fatal("expected a forced shutdown")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("close took %v", elapsed)
	}
	assertGone(t, ready.PID)
}

func TestCloseContextKillsAtOnce(t *testing.T) {
	spec := helperSpec(t, "ignore-term")
	spec.GracePeriod = time.Hour
	p := startHelper(t, spec)
	var ready struct {
		PID int `json:"pid"`
	}
	readJSONLine(t, p.Stdout(), &ready)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	err := p.Close(ctx)
	if errclass.ExitCode(err) != errclass.ExitConnection {
		t.Fatalf("exit %d, err %v", errclass.ExitCode(err), err)
	}
	assertGone(t, ready.PID)
}

// TestCancelledRunLeavesNoProcess is the acceptance check: cancelling the
// start context tears down the child and the grandchild it spawned.
func TestCancelledRunLeavesNoProcess(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	p, err := Start(ctx, helperSpec(t, "spawn-grandchild"))
	if err != nil {
		t.Fatal(err)
	}
	var grand struct {
		PID int `json:"pid"`
	}
	readJSONLine(t, p.Stdout(), &grand)
	child := p.PID()
	if !alive(grand.PID) {
		t.Fatalf("grandchild %d not running before cancel", grand.PID)
	}
	cancel()
	select {
	case <-p.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("child still running after cancel")
	}
	_ = p.Close(context.Background())
	assertGone(t, child)
	assertGone(t, grand.PID)
}

func TestRingKeepsTail(t *testing.T) {
	r := newRing(4)
	for _, s := range []string{"ab", "cde", "f", "0123456789"} {
		_, _ = r.Write([]byte(s))
	}
	if r.String() != "6789" || r.Dropped() != 12 {
		t.Fatalf("ring %q dropped %d", r.String(), r.Dropped())
	}
	r = newRing(4)
	_, _ = r.Write([]byte("abcdef"))
	_, _ = r.Write([]byte("g"))
	if r.String() != "defg" || r.Dropped() != 3 {
		t.Fatalf("ring %q dropped %d", r.String(), r.Dropped())
	}
}
