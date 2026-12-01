package runner_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/errclass"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
)

const failing = `schema_version: 1
name: failing
target: {command: [lablsp]}
secrets:
  token: {from_env: LSPDEV_TEST_TOKEN}
workspace:
  files:
    main.lab: "let x = 1\nx\n"
cases:
  - name: wrong hover
    steps:
      - open: {doc: main.lab}
      - request:
          method: textDocument/hover
          params:
            textDocument: {uri: "${root_uri}/main.lab"}
            position: {line: 1, character: 0}
        assert:
          - text: {contains: "${secrets.token}"}
          - exists: true
            path: $.contents
      - request:
          method: lab/unknown
  - name: unexpected success
    steps:
      - open: {doc: main.lab}
      - request:
          method: textDocument/hover
          params:
            textDocument: {uri: "${root_uri}/main.lab"}
            position: {line: 1, character: 0}
        expect_error: {code: -32601}
  - name: unexpected error
    steps:
      - request: {method: lab/unknown}
      - request: {method: lab/never-sent}
`

func parse(t *testing.T, src string) *schema.Suite {
	t.Helper()
	s, err := schema.Load([]byte(src), "inline.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func secretEnv(string) string { return "hunter2" }

func TestFailuresAreReportedAndRedacted(t *testing.T) {
	r := run(t, parse(t, failing), runner.Options{Target: lab(t), Getenv: secretEnv})
	out := human(t, r)
	if code := errclass.ExitCode(r.Err()); code != errclass.ExitAssertion {
		t.Fatalf("exit %d, want 30\n%s", code, out)
	}
	if r.Counts != (runner.Counts{Failed: 3}) {
		t.Errorf("counts %+v\n%s", r.Counts, out)
	}
	if strings.Contains(out, "hunter2") || !strings.Contains(out, `does not contain "[secret]"`) {
		t.Errorf("the secret is not redacted:\n%s", out)
	}
	cases := r.Suites[0].Cases
	// An assertion failure does not stop the case: the next step runs.
	if n := len(cases[0].Steps); n != 3 || !cases[0].Steps[1].Assertions[1].Passed {
		t.Errorf("wrong hover ran %d steps\n%s", n, out)
	}
	if !strings.Contains(out, "the server answered with a result, not an error") {
		t.Errorf("expect_error on a result:\n%s", out)
	}
	// An error the step did not expect stops the case.
	if n := len(cases[2].Steps); n != 1 || !strings.Contains(cases[2].Reason, "answered with error -32601") {
		t.Errorf("unexpected error: %d steps, %q", n, cases[2].Reason)
	}
}

func TestServerThatCannotStart(t *testing.T) {
	s := parse(t, failing)
	r := run(t, s, runner.Options{Target: &session.Target{Argv: []string{"/nonexistent/lablsp"}}, Getenv: secretEnv, Run: mustRun("wrong")})
	if code := errclass.ExitCode(r.Err()); code != errclass.ExitConnection {
		t.Fatalf("exit %d, want 10: %v", code, r.Err())
	}
	if c := r.Suites[0].Cases[0]; c.Status != runner.Errored || c.Reason == "" || len(r.Suites[0].Cases) != 1 {
		t.Errorf("%+v", c)
	}
}

func TestCaseTimeout(t *testing.T) {
	s := parse(t, `schema_version: 1
name: slow
target: {command: [lablsp]}
workspace:
  files:
    main.lab: "x\n"
cases:
  - name: never settles
    timeout: 300ms
    steps:
      - diagnostics: {doc: main.lab, mode: push, settle: 10s}
`)
	start := time.Now()
	r := run(t, s, runner.Options{Target: lab(t)})
	if code := errclass.ExitCode(r.Err()); code != errclass.ExitIncomplete {
		t.Fatalf("exit %d, want 60: %v", code, r.Err())
	}
	if time.Since(start) > 10*time.Second {
		t.Error("the case timeout did not stop the wait")
	}
	if c := r.Suites[0].Cases[0]; !strings.Contains(c.Reason, "within 300ms") {
		t.Errorf("reason %q", c.Reason)
	}
}

func TestMissingSecretIsUsage(t *testing.T) {
	_, err := runner.Run(context.Background(), parse(t, failing), "x", runner.Options{Getenv: func(string) string { return "" }})
	if errclass.ExitCode(err) != errclass.ExitUsage || !strings.Contains(err.Error(), "LSPDEV_TEST_TOKEN") {
		t.Fatalf("%v", err)
	}
}
