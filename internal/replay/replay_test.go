package replay_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/replay"
	"github.com/phillarmonic/lspdev/internal/testkit"
	"github.com/phillarmonic/lspdev/internal/trace"
)

func readRecording(t *testing.T) *trace.Recording {
	t.Helper()
	f, err := os.Open(labRecording)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rec, err := trace.Read(f)
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

func run(t *testing.T, opts replay.Options, faults ...string) *replay.Report {
	t.Helper()
	link, err := session.Target{Argv: testkit.LabSpec(t, faults...).Argv}.Link(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	r, err := replay.Run(t.Context(), link, readRecording(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCleanReplayMatches(t *testing.T) {
	r := run(t, replay.Options{})
	if len(r.Differences) != 0 {
		t.Fatalf("differences %+v", r.Differences)
	}
	// Seventeen client messages, every one sent; twelve requests compared,
	// initialize and shutdown among them.
	if r.Sent != 17 || r.Compared != 12 || len(r.Skipped) != 0 {
		t.Fatalf("report %+v", r)
	}
}

func TestFaultedServerDiffers(t *testing.T) {
	r := run(t, replay.Options{}, "semantic.hover-range-elsewhere")
	if len(r.Differences) == 0 {
		t.Fatal("no differences")
	}
	// The fault moves the range off the hovered name, so the hover
	// shows another word too.
	ranges := 0
	for _, d := range r.Differences {
		if d.Method != "textDocument/hover" || len(d.Recorded) == 0 || len(d.Live) == 0 {
			t.Errorf("difference %+v", d)
		}
		if strings.HasPrefix(d.Path, "/range/") {
			ranges++
		}
	}
	if ranges == 0 {
		t.Fatalf("no range difference in %+v", r.Differences)
	}
	var seqs []uint64
	for _, d := range r.Differences {
		seqs = append(seqs, d.Seq)
	}
	// Both hovers in the recording moved.
	if len(slices.Compact(seqs)) != 2 {
		t.Fatalf("seqs %v", seqs)
	}
}

func TestErrorAgainstSuccessIsADifference(t *testing.T) {
	r := run(t, replay.Options{}, "capability.hover-method-not-found")
	var paths []string
	for _, d := range r.Differences {
		paths = append(paths, d.Method+" "+d.Path)
	}
	if len(paths) != 2 || paths[0] != "textDocument/hover /error" {
		t.Fatalf("differences %v", paths)
	}
}

func TestRootIsRebased(t *testing.T) {
	r := run(t, replay.Options{Root: "file:///elsewhere"})
	if len(r.Differences) != 0 {
		t.Fatalf("differences %+v", r.Differences)
	}
}

func TestIgnoreDropsPaths(t *testing.T) {
	r := run(t, replay.Options{Ignore: []string{"$.range", "$.contents"}}, "semantic.hover-range-elsewhere")
	if len(r.Differences) != 0 {
		t.Fatalf("differences %+v", r.Differences)
	}
}
