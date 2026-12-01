package record2scenario_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	apptest "github.com/phillarmonic/lspdev/internal/app/test"
	"github.com/phillarmonic/lspdev/internal/record2scenario"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/scenario/schema"
	"github.com/phillarmonic/lspdev/internal/testkit"
	"github.com/phillarmonic/lspdev/internal/trace"
)

func readRecording(t *testing.T) *trace.Recording {
	t.Helper()
	f, err := os.Open("../../testdata/recordings/lab-session.jsonl")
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

func convert(t *testing.T, opts record2scenario.Options) (string, *record2scenario.Result) {
	t.Helper()
	res, err := record2scenario.Convert(readRecording(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = res.Write(dir); err != nil {
		t.Fatal(err)
	}
	return dir, res
}

// TestConvertedRecordingPasses converts the lab recording and runs the
// suite, as written, against the lab.
func TestConvertedRecordingPasses(t *testing.T) {
	dir, res := convert(t, record2scenario.Options{Name: "lab session", Command: testkit.LabSpec(t).Argv})
	suite := filepath.Join(dir, record2scenario.SuiteFile)
	if _, err := schema.LoadFile(suite); err != nil {
		t.Fatalf("the suite does not load: %v", err)
	}
	fixture, err := os.ReadFile(filepath.Join(dir, "workspace", "main.lab"))
	if err != nil || string(fixture) != "let x = 1\nlet y = x + z\ny\n" {
		t.Fatalf("fixture %q, %v", fixture, err)
	}
	// Seventeen client messages, less the four of the lifecycle.
	if res.Steps != 13 || len(res.Skipped) != 4 {
		t.Fatalf("%d steps, skipped %v", res.Steps, res.Skipped)
	}
	r, err := apptest.Run(t.Context(), []string{suite}, runner.Options{})
	if err != nil {
		t.Fatalf("%v\n%+v", err, details(r))
	}
	if r == nil || len(r.Suites) != 1 || len(r.Suites[0].Cases) != 1 || r.Suites[0].Cases[0].Status != runner.Passed {
		t.Fatalf("result %s", details(r))
	}
}

func details(r *runner.Result) string {
	if r == nil {
		return "no result"
	}
	var b strings.Builder
	for _, s := range r.Suites {
		for _, c := range s.Cases {
			b.WriteString(c.Name + " " + string(c.Status) + " " + c.Reason + "\n")
			for _, st := range c.Steps {
				for _, a := range st.Assertions {
					if !a.Passed {
						b.WriteString("  " + a.Message + "\n" + a.Diff + "\n")
					}
				}
				if st.Error != "" {
					b.WriteString("  " + st.Error + "\n")
				}
			}
		}
	}
	return b.String()
}

func TestRootBecomesAVariable(t *testing.T) {
	_, res := convert(t, record2scenario.Options{Command: []string{"lab"}})
	doc := string(res.Files[record2scenario.SuiteFile])
	if strings.Contains(doc, "file:///w") || !strings.Contains(doc, "${root_uri}/main.lab") {
		t.Fatalf("suite:\n%s", doc)
	}
	if !strings.HasPrefix(doc, "schema_version: 1\nname: recording ") || !strings.Contains(doc, "command: [lab]") {
		t.Fatalf("suite:\n%s", doc)
	}
}

func TestEscapesDollarBraces(t *testing.T) {
	rec := readRecording(t)
	for i, e := range rec.Entries {
		if strings.Contains(string(e.Message), `"method":"textDocument/didOpen"`) {
			rec.Entries[i].Message = []byte(strings.Replace(string(e.Message), "let x = 1", "let x = 1 # ${HOME}", 1))
		}
	}
	res, err := record2scenario.Convert(rec, record2scenario.Options{Command: []string{"lab"}})
	if err != nil {
		t.Fatal(err)
	}
	if doc := string(res.Files[record2scenario.SuiteFile]); !strings.Contains(doc, "$${HOME}") {
		t.Fatalf("suite:\n%s", doc)
	}
	if _, err = schema.Load(res.Files[record2scenario.SuiteFile], "converted"); err != nil {
		t.Fatal(err)
	}
}

func TestWriteRefusesToOverwrite(t *testing.T) {
	dir, res := convert(t, record2scenario.Options{Command: []string{"lab"}})
	if err := res.Write(dir); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("err %v", err)
	}
}

func TestNeedsAServer(t *testing.T) {
	rec := readRecording(t)
	rec.Header.Server = nil
	if _, err := record2scenario.Convert(rec, record2scenario.Options{}); err == nil {
		t.Fatal("converted a recording with no server")
	}
}
