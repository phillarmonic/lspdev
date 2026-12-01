//go:build unix

package buildrun

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestCancelKillsTheWholeBuild cancels a build whose tool started a
// child of its own, as go build starts the compiler, and checks the
// child is gone too.
func TestCancelKillsTheWholeBuild(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan Result, 1)
	go func() {
		done <- Run(ctx, Spec{Argv: []string{"sh", "-c", "sleep 60 & echo $! > " + pidFile + "; wait"}})
	}()
	pid := waitPID(t, pidFile)
	cancel()
	select {
	case got := <-done:
		if got.Class != ClassCanceled {
			t.Errorf("class %s: %v", got.Class, got.Err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the build outlived its context")
	}
	assertGone(t, pid)
}

func waitPID(t *testing.T, path string) int {
	t.Helper()
	for range 200 {
		if b, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(b)) != "" {
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			return pid
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("the build never started its child")
	return 0
}

// assertGone waits for a process to disappear.
func assertGone(t *testing.T, pid int) {
	t.Helper()
	for range 200 {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("process %d is still running", pid)
}
