package lspdevtest_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/testkit"
	"github.com/phillarmonic/lspdev/lspdevtest"
	"github.com/phillarmonic/lspdev/testdata/servers/lablsp/lab"
)

// labInProcess serves the lab server in the test's own process.
func labInProcess(args ...string) lspdevtest.Option {
	return lspdevtest.InProcess(func(r io.Reader, w io.Writer) error {
		stream := struct {
			io.Reader
			io.Writer
			io.Closer
		}{r, w, io.NopCloser(nil)}
		if code := lab.Run(context.Background(), args, stream, io.Discard, io.Discard); code != 0 {
			return fmt.Errorf("the lab server exited with code %d", code)
		}
		return nil
	})
}

var labSuites = []string{"../testdata/scenarios/features", "../testdata/scenarios/autofix", "../testdata/snapshots/lab.yaml"}

// TestLabSuitesInProcessMatchTheBinary runs the lab suites against the
// lab server twice, as a child process and in process, and checks every
// case ends the same way.
func TestLabSuitesInProcessMatchTheBinary(t *testing.T) {
	var binary, inProcess []lspdevtest.Case
	t.Run("binary", func(t *testing.T) {
		for _, s := range labSuites {
			binary = append(binary, lspdevtest.Run(t, s, lspdevtest.Command(testkit.LabLSP(t))).Cases...)
		}
	})
	t.Run("in process", func(t *testing.T) {
		for _, s := range labSuites {
			inProcess = append(inProcess, lspdevtest.Run(t, s, labInProcess()).Cases...)
		}
	})
	if len(binary) < 40 {
		t.Fatalf("only %d cases ran", len(binary))
	}
	if !slices.Equal(binary, inProcess) {
		t.Fatalf("results differ:\nbinary:     %v\nin process: %v", binary, inProcess)
	}
}

func TestCheckTheLabServer(t *testing.T) {
	res := lspdevtest.Check(t, labInProcess(), lspdevtest.WithWorkspace("../testdata/check/lab"), lspdevtest.WithSpec("3.17", "3.18"))
	for _, v := range res.Violations {
		if v.Severity == "error" {
			t.Errorf("violation %+v", v)
		}
	}
}

// TestFailuresNameTheRule runs a failing suite in a child test binary and
// checks its output names the broken rule, the spec section, and the
// failed assertion.
func TestFailuresNameTheRule(t *testing.T) {
	if os.Getenv("LSPDEVTEST_FAILING_DEMO") != "" {
		return
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestFailingDemo$", "-test.v") // #nosec G204 -- this test binary
	cmd.Env = append(os.Environ(), "LSPDEVTEST_FAILING_DEMO=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("the failing demo passed:\n%s", out)
	}
	for _, want := range []string{
		"--- FAIL: TestFailingDemo/hover/hover_shows_the_definition/vscode@3.17",
		"error LSP-SHAPE-004 textDocument/hover",
		`required property "contents" is missing`,
		"specification/#metaModel",
		"--- PASS: TestFailingDemo/hover/no_hover_between_names/vscode@3.17",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestFailingDemo(t *testing.T) {
	if os.Getenv("LSPDEVTEST_FAILING_DEMO") == "" {
		t.Skip("run by TestFailuresNameTheRule")
	}
	lspdevtest.Run(t, "../testdata/scenarios/features/hover.yaml", labInProcess("--fault", "hover.missing-contents"), lspdevtest.WithClientProfile("vscode"), lspdevtest.WithSpec("3.17"))
}
