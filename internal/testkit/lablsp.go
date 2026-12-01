package testkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/process"
)

var lab struct {
	err  error
	path string
	once sync.Once
}

// LabLSP builds testdata/servers/lablsp once per test binary and returns
// the path of the executable. The build lands in a temporary directory
// that outlives the test, so every test in the binary shares it.
func LabLSP(t testing.TB) string {
	t.Helper()
	lab.once.Do(func() {
		dir, err := os.MkdirTemp("", "lspdev-lablsp-")
		if err != nil {
			lab.err = err
			return
		}
		name := "lablsp"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		out := filepath.Join(dir, name)
		cmd := exec.Command("go", "build", "-o", out, "./testdata/servers/lablsp") //nolint:gosec // G204: out is a path this function created
		cmd.Dir = ModuleRoot()
		if b, err := cmd.CombinedOutput(); err != nil {
			lab.err = &buildError{err: err, output: string(b)}
			return
		}
		lab.path = out
	})
	if lab.err != nil {
		t.Fatalf("build lab server: %v", lab.err)
	}
	return lab.path
}

// LabSpec runs the lab server with the named faults enabled.
func LabSpec(t testing.TB, faults ...string) process.Spec {
	t.Helper()
	argv := []string{LabLSP(t)}
	for _, f := range faults {
		argv = append(argv, "--fault", f)
	}
	return process.Spec{Argv: argv, GracePeriod: 3 * time.Second}
}

// ModuleRoot is the directory holding lspdev's go.mod.
func ModuleRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("testkit: runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

type buildError struct {
	err    error
	output string
}

func (e *buildError) Error() string { return e.err.Error() + "\n" + e.output }
func (e *buildError) Unwrap() error { return e.err }
