//go:build integration

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/phillarmonic/lspdev/lspdevtest"
)

// checkout returns the directory named by env, or def when env is unset,
// and skips t when the directory does not exist.
func checkout(t *testing.T, env, def string) string {
	t.Helper()
	dir := os.Getenv(env)
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			t.Skipf("no home directory: %v", err)
		}
		dir = filepath.Join(home, def)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("%s not found; set %s to run this test", dir, env)
	}
	return dir
}

// build compiles pkg inside dir into a temporary binary named name.
func build(t *testing.T, dir, pkg, name string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), name)
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, pkg)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", name, err, out)
	}
	return bin
}

func TestDrunLanguageServer(t *testing.T) {
	dir := checkout(t, "LSPDEV_DRUN_DIR", "repos/phillarmonic/drun-sol/drun")
	bin := build(t, dir, "./cmd/xdrun", "xdrun")
	lspdevtest.Run(t, "../../testdata/dogfood/drun", lspdevtest.Command(bin, "cmd:lsp"))
}
