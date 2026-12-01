package process

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"
)

// helperEnv selects a helper behaviour when the test binary re-executes
// itself as a child process.
const helperEnv = "LSPDEV_PROCESS_HELPER"

func TestMain(m *testing.M) {
	if mode := os.Getenv(helperEnv); mode != "" {
		os.Exit(runHelper(mode))
	}
	os.Exit(m.Run())
}

// runHelper is the child side of the process tests.
func runHelper(mode string) int {
	switch mode {
	case "cwd":
		dir, _ := os.Getwd()
		printJSON(map[string]string{"cwd": dir})
		drainStdin()
	case "env":
		printJSON(map[string]string{"value": os.Getenv(os.Getenv("LSPDEV_HELPER_KEY"))})
		drainStdin()
	case "stderr-flood":
		_, _ = os.Stderr.Write([]byte(strings.Repeat("x", 1<<20) + "TAIL"))
		printJSON(map[string]bool{"ok": true})
		drainStdin()
	case "early-exit":
		fmt.Fprint(os.Stderr, "boom: missing config")
		return 3
	case "last-words":
		// A large final write that is still in the pipe when the child exits.
		_, _ = os.Stdout.Write([]byte(strings.Repeat("y", 256<<10) + "\nEND\n"))
		return 0
	case "ignore-term":
		signal.Ignore(os.Interrupt, syscall.SIGTERM)
		printJSON(map[string]int{"pid": os.Getpid()})
		time.Sleep(time.Hour)
	case "spawn-grandchild":
		signal.Ignore(os.Interrupt, syscall.SIGTERM)
		pid, err := spawnGrandchild()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		printJSON(map[string]int{"pid": pid})
		time.Sleep(time.Hour)
	default:
		drainStdin()
	}
	return 0
}

// spawnGrandchild starts an ignore-term helper that inherits our stdio and
// process tree, and returns its pid once it reports ready.
func spawnGrandchild() (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	attr := &os.ProcAttr{
		Env:   mergeEnv(Spec{Env: map[string]string{helperEnv: "ignore-term"}}),
		Files: []*os.File{nil, w, os.Stderr},
	}
	proc, err := os.StartProcess(exe, []string{exe}, attr)
	_ = w.Close()
	if err != nil {
		return 0, err
	}
	line, err := bufio.NewReader(r).ReadBytes('\n')
	_ = r.Close()
	if err != nil {
		return 0, err
	}
	var got struct {
		PID int `json:"pid"`
	}
	if err := json.Unmarshal(line, &got); err != nil {
		return 0, err
	}
	_ = proc.Release()
	return got.PID, nil
}

func printJSON(v any) {
	b, _ := json.Marshal(v)
	_, _ = os.Stdout.Write(append(b, '\n'))
}

func drainStdin() { _, _ = io.Copy(io.Discard, os.Stdin) }

// helperSpec runs the test binary as a child in the given mode.
func helperSpec(t *testing.T, mode string) Spec {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Spec{
		Argv: []string{exe},
		Env:  map[string]string{helperEnv: mode},
		// Generous: a -race helper binary can take a while to start or exit.
		GracePeriod: 3 * time.Second,
	}
}

func startHelper(t *testing.T, spec Spec) *Proc {
	t.Helper()
	p, err := Start(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close(context.Background()) })
	return p
}

func readJSONLine(t *testing.T, r io.Reader, v any) {
	t.Helper()
	line, err := bufio.NewReader(r).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read helper line %q: %v", line, err)
	}
	if err := json.Unmarshal(line, v); err != nil {
		t.Fatalf("decode helper line %q: %v", line, err)
	}
}

// assertGone waits for pid to disappear; an orphan is reaped by init, so
// it can take a moment after the kill.
func assertGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !alive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("pid %d survived the run", pid)
}
