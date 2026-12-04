package sarif_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/render/sarif"
)

func TestEmptyLogIsValidShape(t *testing.T) {
	var b bytes.Buffer
	if err := sarif.New("lspdev", "0.1.0", "https://example.test").Write(&b); err != nil {
		t.Fatal(err)
	}
	want := `{
  "$schema": "https://json.schemastore.org/sarif-2.1.0.json",
  "version": "2.1.0",
  "runs": [
    {
      "tool": {
        "driver": {
          "name": "lspdev",
          "version": "0.1.0",
          "informationUri": "https://example.test",
          "rules": []
        }
      },
      "results": []
    }
  ]
}
`
	if b.String() != want {
		t.Fatalf("got:\n%s", b.String())
	}
}

func TestAutomationDetailsMarksTheRun(t *testing.T) {
	log := sarif.New("lspdev", "", "")
	log.Runs[0].AutomationDetails = &sarif.AutomationDetails{ID: "lspdev/vscode/3.17"}
	var b bytes.Buffer
	if err := log.Write(&b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.Contains(out, `"automationDetails": {`) || !strings.Contains(out, `"id": "lspdev/vscode/3.17"`) {
		t.Fatalf("category missing from:\n%s", out)
	}
}

func TestResultMembersInSpecOrder(t *testing.T) {
	log := sarif.New("lspdev", "", "")
	log.Runs[0].Results = append(log.Runs[0].Results, sarif.Result{
		RuleID: "LSP-X-001", Level: sarif.LevelError, Message: sarif.Message{Text: "m"},
		Locations: []sarif.Location{{PhysicalLocation: sarif.PhysicalLocation{ArtifactLocation: sarif.ArtifactLocation{URI: "file:///a"}}}},
	})
	var b bytes.Buffer
	if err := log.Write(&b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	order := []string{`"ruleId"`, `"ruleIndex"`, `"level"`, `"message"`, `"locations"`, `"uri": "file:///a"`}
	last := -1
	for _, k := range order {
		i := strings.Index(out, k)
		if i < last {
			t.Fatalf("%s out of order in:\n%s", k, out)
		}
		last = i
	}
}
