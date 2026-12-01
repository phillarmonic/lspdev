package cli_test

import (
	"strings"
	"testing"
)

func TestRulesCommand(t *testing.T) {
	code, out, errOut := run("--format", "json", "rules", "--spec", "all")
	if code != 0 || !strings.HasPrefix(out, `{"ok":true,"command":"rules","result":{"spec":"all","rules":[`) {
		t.Fatalf("code %d stderr %s out %s", code, errOut, out)
	}
	if code, _, _ = run("rules", "--spec", "3.16"); code != 2 {
		t.Fatalf("bad spec: code %d", code)
	}
	if code, _, _ = run("rules", "extra"); code != 2 {
		t.Fatalf("argument: code %d", code)
	}
}
