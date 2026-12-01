package release

import (
	"slices"
	"strings"
	"testing"
)

func TestArchiveName(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"v1.2.3", "lspdev_1.2.3_linux_amd64.tar.gz"},
		{"1.2.3", "lspdev_1.2.3_linux_amd64.tar.gz"},
		{"", "lspdev_0.0.0-dev_linux_amd64.tar.gz"},
		{"refs/heads/main", "lspdev_refs-heads-main_linux_amd64.tar.gz"},
	} {
		if got := ArchiveName(tc.in, "linux", "amd64"); got != tc.want {
			t.Errorf("ArchiveName(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
	if got := ArchiveName("1.2.3", "windows", "arm64"); got != "lspdev_1.2.3_windows_arm64.zip" {
		t.Errorf("windows archive = %s", got)
	}
}

func TestDefaultTargetsCoverSixTriples(t *testing.T) {
	targets := DefaultTargets()
	if len(targets) != 6 {
		t.Fatalf("%d targets, want 6", len(targets))
	}
	for _, osName := range []string{"linux", "darwin", "windows"} {
		for _, arch := range []string{"amd64", "arm64"} {
			if !slices.Contains(targets, Target{GOOS: osName, GOARCH: arch}) {
				t.Errorf("missing %s/%s", osName, arch)
			}
		}
	}
}

func TestLdflagsStampEveryVersionField(t *testing.T) {
	got := ldflags(Options{
		Version:   "0.1.0",
		Commit:    "abc123",
		BuildTime: "2026-12-01T00:00:00Z",
		Policy:    "git_commit",
	})
	for _, want := range []string{
		"-s ",
		"-w ",
		modulePath + "/internal/version.Version=0.1.0",
		modulePath + "/internal/version.Commit=abc123",
		modulePath + "/internal/version.BuildTime=2026-12-01T00:00:00Z",
		modulePath + "/internal/version.BuildTimePolicy=git_commit",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ldflags missing %q: %s", want, got)
		}
	}
}

func TestExecutableNameForWindows(t *testing.T) {
	if got := executableNameFor("windows"); got != "lspdev.exe" {
		t.Errorf("windows member = %s", got)
	}
	if got := executableNameFor("linux"); got != "lspdev" {
		t.Errorf("linux member = %s", got)
	}
}

func TestPackRequiresRootAndOutDir(t *testing.T) {
	if err := Pack(Options{}); err == nil {
		t.Fatal("Pack accepted empty options")
	}
}
