package buildrun

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func fake(run func(argv []string, stdout, stderr io.Writer) error) Spec {
	return Spec{
		LookPath: func(string) (string, error) { return "/tool", nil },
		Run: func(_ context.Context, argv []string, _ string, _ []string, stdout, stderr io.Writer) error {
			return run(argv, stdout, stderr)
		},
	}
}

func TestClasses(t *testing.T) {
	if got := Run(t.Context(), Spec{}); got.Class != ClassUsage {
		t.Errorf("empty argv: %s", got.Class)
	}
	if got := Run(t.Context(), Spec{Argv: []string{"lspdev-no-such-build-tool"}}); got.Class != ClassNotFound {
		t.Errorf("missing tool: %s %v", got.Class, got.Err)
	}
	s := fake(func([]string, io.Writer, io.Writer) error { return context.DeadlineExceeded })
	s.Argv = []string{"tool"}
	if got := Run(t.Context(), s); got.Class != ClassTimeout {
		t.Errorf("timeout: %s", got.Class)
	}
	s.Run = func(context.Context, []string, string, []string, io.Writer, io.Writer) error { return context.Canceled }
	if got := Run(t.Context(), s); got.Class != ClassCanceled {
		t.Errorf("cancel: %s", got.Class)
	}
	s = Spec{Argv: []string{os.Args[0], "-test.run=^TestHelperExit2$"}, Env: map[string]string{"LSPDEV_BUILDRUN_HELPER": "exit2"}}
	if got := Run(t.Context(), s); got.Class != ClassNonzero || got.ExitCode != 2 {
		t.Errorf("nonzero: %s %d %v", got.Class, got.ExitCode, got.Err)
	}
}

func TestHelperExit2(t *testing.T) {
	if os.Getenv("LSPDEV_BUILDRUN_HELPER") == "exit2" {
		os.Exit(2)
	}
}

func TestBoundedOutput(t *testing.T) {
	s := fake(func(_ []string, stdout, stderr io.Writer) error {
		_, _ = io.WriteString(stdout, "abcdefgh")
		_, _ = io.WriteString(stderr, "ijklmnop")
		return nil
	})
	s.Argv, s.OutputLimit = []string{"tool"}, 4
	got := Run(t.Context(), s)
	if got.Stdout != "abcd" || got.StdoutDropped != 4 || got.Stderr != "ijkl" || got.StderrDropped != 4 {
		t.Fatalf("%+v", got)
	}
}

func TestAFailedBuildKeepsTheLastGoodArtifact(t *testing.T) {
	dir := t.TempDir()
	final := filepath.Join(dir, "server")
	if err := os.WriteFile(final, []byte("good"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The build writes half a binary to {out}, then fails.
	s := fake(func(argv []string, _, stderr io.Writer) error {
		if argv[2] != final+".next" {
			t.Errorf("{out} became %q", argv[2])
		}
		_ = os.WriteFile(argv[2], []byte("bad"), 0o600)
		_, _ = io.WriteString(stderr, "main.go:1: syntax error")
		return errors.New("exit status 1")
	})
	s.Argv, s.Artifact = []string{"go", "-o", "{out}"}, final
	got := Run(t.Context(), s)
	if got.OK() || got.Promoted || got.Log() != "main.go:1: syntax error" {
		t.Fatalf("%+v", got)
	}
	if b, _ := os.ReadFile(final); string(b) != "good" {
		t.Fatalf("artifact is %q", b)
	}
	if _, err := os.Stat(final + ".next"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staging left behind: %v", err)
	}
	s.Run = func(_ context.Context, argv []string, _ string, _ []string, _, _ io.Writer) error {
		return os.WriteFile(argv[2], []byte("newer"), 0o600)
	}
	if got := Run(t.Context(), s); !got.Promoted {
		t.Fatalf("%+v", got)
	}
	if b, _ := os.ReadFile(final); string(b) != "newer" {
		t.Fatalf("artifact is %q", b)
	}
}

func TestArtifactNeedsOut(t *testing.T) {
	s := fake(func([]string, io.Writer, io.Writer) error { return nil })
	s.Argv, s.Artifact = []string{"go", "build"}, filepath.Join(t.TempDir(), "server")
	if got := Run(t.Context(), s); got.Class != ClassUsage {
		t.Fatalf("%+v", got)
	}
	s.Argv = []string{"go", "build", "-o", "{out}"}
	if got := Run(t.Context(), s); got.OK() || got.Err == nil {
		t.Fatalf("a build that wrote nothing was promoted: %+v", got)
	}
}
