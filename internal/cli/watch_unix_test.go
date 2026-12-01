//go:build unix

package cli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/cli"
	"github.com/phillarmonic/lspdev/internal/testkit"
)

// TestCtrlCLeavesNoProcesses stops watch once while a build runs and once
// while a suite's server runs, and checks neither process survives.
func TestCtrlCLeavesNoProcesses(t *testing.T) {
	suite := filepath.Join(testkit.ModuleRoot(), "testdata", "snapshots", "lab.yaml")
	for name, args := range map[string]func(dir, pidFile string) []string{
		// The build starts a child of its own, as go build starts the
		// compiler, and waits for it.
		"during a build": func(dir, pidFile string) []string {
			script := filepath.Join(dir, "build.sh")
			if err := os.WriteFile(script, []byte("#!/bin/sh\nsleep 60 &\necho $! > "+pidFile+"\nwait\n"), 0o700); err != nil { // #nosec G306 -- an executable test script
				t.Fatal(err)
			}
			return []string{"--watch", dir, "--build", script, suite, "--", testkit.LabLSP(t)}
		},
		// The server never answers initialize, so the suite is still
		// running when watch is stopped.
		"during a suite": func(dir, pidFile string) []string {
			return []string{"--watch", dir, suite, "--", "sh", "-c", "echo $$ > " + pidFile + "; exec sleep 60"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			pidFile := filepath.Join(dir, "child.pid")
			argv := args(dir, pidFile)
			ctx, cancel := context.WithCancel(t.Context())
			var stderr bytes.Buffer
			done := make(chan error, 1)
			go func() {
				done <- cli.RunWatch(ctx, &cli.Env{Stdout: &bytes.Buffer{}, Stderr: &stderr, Args: argv})
			}()
			pid := waitPID(t, pidFile)
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(15 * time.Second):
				t.Fatal("watch did not stop")
			}
			assertGone(t, pid)
			if !strings.Contains(stderr.String(), "stopped after") {
				t.Errorf("stderr:\n%s", stderr.String())
			}
		})
	}
}

func waitPID(t *testing.T, path string) int {
	t.Helper()
	for range 400 {
		if b, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(b)) != "" {
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			return pid
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("no child started")
	return 0
}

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
