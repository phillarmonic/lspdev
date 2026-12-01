package procstats_test

import (
	"os"
	"os/exec"
	"runtime"
	"testing"

	"github.com/phillarmonic/lspdev/internal/procstats"
)

const allocate = 64 << 20

// TestMain lets the test binary act as a child that touches 64 MiB.
func TestMain(m *testing.M) {
	if os.Getenv("PROCSTATS_CHILD") == "1" {
		b := make([]byte, allocate)
		for i := range b {
			b[i] = byte(i)
		}
		runtime.KeepAlive(b)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestPeakCoversWhatTheChildTouched(t *testing.T) {
	cmd := exec.Command(os.Args[0]) // #nosec G204 -- the test binary itself
	cmd.Env = append(os.Environ(), "PROCSTATS_CHILD=1")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	got, ok := procstats.Peak(cmd.ProcessState)
	switch runtime.GOOS {
	case "darwin", "linux", "freebsd", "netbsd", "openbsd", "dragonfly":
		if !ok || got < allocate {
			t.Fatalf("peak %d, %v; the child touched %d bytes", got, ok, allocate)
		}
	default:
		if ok {
			t.Fatalf("peak %d on %s, which records none", got, runtime.GOOS)
		}
	}
}

func TestPeakOfARunningProcessIsUnknown(t *testing.T) {
	if _, ok := procstats.Peak(nil); ok {
		t.Fatal("a nil state has a peak")
	}
}
