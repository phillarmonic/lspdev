package cli_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/cli"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/render"
)

// probeErrors maps a class name to the error the test-only probe command
// returns, covering every exit class.
var probeErrors = map[string]error{
	"ok":               nil,
	"usage":            errclass.Usage{Msg: "probe usage"},
	"connection":       errclass.Connection{Err: errors.New("probe spawn failed")},
	"protocol":         errclass.Protocol{Err: errors.New("probe bad frame")},
	"assertion":        errclass.Assertion{Err: errors.New("probe expectation")},
	"interface_change": errclass.InterfaceChange{Err: errors.New("probe changed")},
	"budget":           errclass.Budget{Err: errors.New("probe p95 over budget")},
	"incomplete":       errclass.Incomplete{Err: errors.New("probe indeterminate")},
	"internal":         errclass.Internal{Err: errors.New("probe bug")},
	"unclassified":     errors.New("probe plain error"),
}

var wantCode = map[string]int{
	"ok": 0, "usage": 2, "connection": 10, "protocol": 20, "assertion": 30,
	"interface_change": 40, "budget": 50, "incomplete": 60, "internal": 70, "unclassified": 70,
}

func init() {
	cli.Register(cli.Command{
		Name:    "probe",
		Summary: "test-only: fail with the named exit class",
		Run: func(env *cli.Env) error {
			if len(env.Args) == 2 && env.Args[1] == "rendered" {
				err := probeErrors[env.Args[0]]
				_ = render.SuccessJSON(env.Stdout, "probe", map[string]string{"own": "envelope"})
				return errclass.Rendered{Err: err}
			}
			if len(env.Args) != 1 {
				return errclass.Usage{Msg: "probe needs a class"}
			}
			return probeErrors[env.Args[0]]
		},
	})
}

// TestMain lets the test binary act as the lspdev process for subprocess
// exit-code tests.
func TestMain(m *testing.M) {
	if os.Getenv("LSPDEV_EXIT_PROBE") == "1" {
		os.Exit(cli.Run(append([]string{"lspdev"}, os.Args[1:]...), os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

func TestProcessExitCodeForEveryClass(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for class, want := range wantCode {
		t.Run(class, func(t *testing.T) {
			cmd := exec.Command(self, "probe", class)
			cmd.Env = append(os.Environ(), "LSPDEV_EXIT_PROBE=1")
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			_ = cmd.Run()
			if got := cmd.ProcessState.ExitCode(); got != want {
				t.Fatalf("exit %d, want %d (stderr %q)", got, want, stderr.String())
			}
			if want != 0 && !strings.HasPrefix(stderr.String(), "lspdev: probe") {
				t.Fatalf("stderr %q", stderr.String())
			}
			if stdout.Len() != 0 {
				t.Fatalf("human mode wrote to stdout: %q", stdout.String())
			}
		})
	}
}

func TestJSONFailureGoesToStdoutAndMessageToStderr(t *testing.T) {
	for class, want := range wantCode {
		if want == 0 {
			continue
		}
		var stdout, stderr bytes.Buffer
		code := cli.Run([]string{"lspdev", "--format", "json", "probe", class}, &stdout, &stderr)
		if code != want {
			t.Errorf("%s: code %d, want %d", class, code, want)
		}
		wantClass := class
		if class == "unclassified" {
			wantClass = "internal"
		}
		if !strings.HasPrefix(stdout.String(), `{"ok":false,"command":"probe","error":"probe`) ||
			!strings.Contains(stdout.String(), `"class":"`+wantClass+`"`) {
			t.Errorf("%s: stdout %q", class, stdout.String())
		}
		if !strings.HasPrefix(stderr.String(), "lspdev: probe") || strings.Contains(stderr.String(), "{") {
			t.Errorf("%s: stderr %q", class, stderr.String())
		}
	}
}

func TestRenderedErrorKeepsCommandEnvelope(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"lspdev", "--format", "json", "probe", "assertion", "rendered"}, &stdout, &stderr)
	if code != 30 {
		t.Fatalf("code %d", code)
	}
	if stdout.String() != `{"ok":true,"command":"probe","result":{"own":"envelope"}}`+"\n" {
		t.Fatalf("stdout %q", stdout.String())
	}
}

func TestJSONOutputIsByteStable(t *testing.T) {
	for _, args := range [][]string{
		{"--format", "json", "version"},
		{"--format", "json", "probe", "budget"},
		{"--format", "json", "nope"},
	} {
		var first string
		for i := range 5 {
			var stdout, stderr bytes.Buffer
			cli.Run(append([]string{"lspdev"}, args...), &stdout, &stderr)
			if i == 0 {
				first = stdout.String()
				continue
			}
			if stdout.String() != first {
				t.Fatalf("%v: run %d differs", args, i)
			}
		}
		if first == "" {
			t.Fatalf("%v: no stdout", args)
		}
	}
}

func TestUsageErrorsInJSONMode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"lspdev", "--format", "json", "nope"}, &stdout, &stderr); code != 2 {
		t.Fatalf("code %d", code)
	}
	want := `{"ok":false,"command":"nope","error":"unknown command nope","class":"usage","exit_code":2}` + "\n"
	if stdout.String() != want {
		t.Fatalf("stdout %q", stdout.String())
	}
}
