package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/cli"
)

func run(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := cli.Run(append([]string{"lspdev"}, args...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestVersionJSONCarriesEveryMcpdevField(t *testing.T) {
	code, out, errOut := run("--format", "json", "version")
	if code != 0 {
		t.Fatalf("code %d stderr=%s", code, errOut)
	}
	for _, want := range []string{
		`{"ok":true,"command":"version","result":{"version":`,
		`"commit":`, `"build_time":`, `"build_time_policy":`,
		`"goos":`, `"goarch":`, `"snapshot_schema":1`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s in %s", want, out)
		}
	}
}

func TestVersionHuman(t *testing.T) {
	code, out, _ := run("version")
	if code != 0 || !strings.Contains(out, "build_time_policy ") {
		t.Fatalf("code %d out %q", code, out)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"nope"},
		{"--format", "xml", "version"},
		{"--format"},
		{"--bogus", "version"},
		{"version", "extra"},
	} {
		if code, _, _ := run(args...); code != 2 {
			t.Errorf("%v: code %d, want 2", args, code)
		}
	}
}

func TestHelpListsRegisteredCommands(t *testing.T) {
	code, out, _ := run("--help")
	if code != 0 || !strings.Contains(out, "version") {
		t.Fatalf("code %d out %q", code, out)
	}
}

func TestRegisterRejectsDuplicates(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate registration did not panic")
		}
	}()
	cli.Register(cli.Command{Name: "version", Run: func(*cli.Env) error { return nil }})
}
