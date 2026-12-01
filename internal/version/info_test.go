package version

import (
	"runtime/debug"
	"testing"
)

func TestCurrentFillsEveryField(t *testing.T) {
	info := Current()
	if info.Version == "" || info.Commit == "" || info.BuildTime == "" || info.BuildTimePolicy == "" {
		t.Fatalf("empty fields %+v", info)
	}
	if info.GOOS == "" || info.GOARCH == "" {
		t.Fatalf("platform %+v", info)
	}
	if info.SnapshotSchema != SnapshotSchemaVersion {
		t.Fatalf("schema %d", info.SnapshotSchema)
	}
}

func TestFillFromBuildInfo(t *testing.T) {
	info := Info{Version: defaultVersion, Commit: unknown, BuildTime: unknown, BuildTimePolicy: PolicyUnknown}
	fillFromBuildInfo(&info, &debug.BuildInfo{
		Main: debug.Module{Version: "v1.2.3"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abc"},
			{Key: "vcs.time", Value: "2026-01-02T03:04:05Z"},
		},
	})
	want := Info{Version: "1.2.3", Commit: "abc", BuildTime: "2026-01-02T03:04:05Z", BuildTimePolicy: PolicyVCSTime}
	if info != want {
		t.Fatalf("got %+v want %+v", info, want)
	}
}

func TestFillFromBuildInfoKeepsStampedValues(t *testing.T) {
	info := Info{Version: "9.9.9", Commit: "stamped", BuildTime: "t", BuildTimePolicy: PolicyGitCommit}
	fillFromBuildInfo(&info, &debug.BuildInfo{
		Main:     debug.Module{Version: "v1.2.3"},
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abc"}, {Key: "vcs.time", Value: "x"}},
	})
	if info.Version != "9.9.9" || info.Commit != "stamped" || info.BuildTime != "t" || info.BuildTimePolicy != PolicyGitCommit {
		t.Fatalf("stamped values overwritten: %+v", info)
	}
}
