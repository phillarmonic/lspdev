package cli_test

import (
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/lspdev/internal/testkit"
)

const benchSuite = "../../testdata/bench/hover.yaml"

// benchJSON is the part of bench's JSON result the tests read.
type benchJSON struct {
	Result struct {
		Methods map[string]struct {
			Count int     `json:"count"`
			P50   float64 `json:"p50Ms"`
			P95   float64 `json:"p95Ms"`
			P99   float64 `json:"p99Ms"`
		} `json:"methods"`
		Budgets []struct {
			Metric   string  `json:"metric"`
			Stat     string  `json:"stat"`
			Source   string  `json:"source"`
			Actual   float64 `json:"actual"`
			Exceeded bool    `json:"exceeded"`
		} `json:"budgets"`
		Regressions []struct {
			Metric string `json:"metric"`
		} `json:"regressions"`
		Startup struct {
			Count int     `json:"count"`
			P50   float64 `json:"p50Ms"`
		} `json:"startup"`
		Sessions int `json:"sessions"`
	} `json:"result"`
	ExitCode int `json:"exit_code"`
}

func bench(t *testing.T, args ...string) (int, benchJSON) {
	t.Helper()
	code, stdout, stderr := run(append([]string{"--format", "json", "bench"}, args...)...)
	var out benchJSON
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("exit %d, not JSON: %v\n%s%s", code, err, stdout, stderr)
	}
	return code, out
}

// TestBenchSlowHoverExceedsTheSuiteBudget: the suite budgets hover at
// 100ms, and the lab's slow.hover fault answers in 250ms.
func TestBenchSlowHoverExceedsTheSuiteBudget(t *testing.T) {
	slow := testkit.LabSpec(t, "slow.hover").Argv
	code, out := bench(t, append([]string{"--runs", "2", "--warmup", "0", benchSuite, "--"}, slow...)...)
	r := out.Result
	if code != 50 || out.ExitCode != 50 {
		t.Fatalf("exit %d, want 50: %+v", code, r)
	}
	hover := r.Methods["textDocument/hover"]
	if hover.Count != 6 || hover.P50 < 250 || hover.P95 < hover.P50 || hover.P99 < hover.P95 {
		t.Fatalf("hover %+v", hover)
	}
	if r.Sessions != 2 || r.Startup.Count != 2 || r.Startup.P50 <= 0 {
		t.Fatalf("startup %+v over %d sessions", r.Startup, r.Sessions)
	}
	var over []string
	for _, b := range r.Budgets {
		if b.Exceeded {
			over = append(over, b.Metric+":"+b.Stat+" from "+b.Source)
		}
	}
	if len(r.Budgets) != 2 || len(over) != 1 || !strings.HasPrefix(over[0], "textDocument/hover:p95 from ") {
		t.Fatalf("budgets %+v", r.Budgets)
	}
}

func TestBenchCleanServerWithinBudgetAndBaseline(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.json")
	lab := testkit.LabSpec(t).Argv
	code, out := bench(t, append([]string{"--runs", "2", "--save-baseline", base, benchSuite, "--"}, lab...)...)
	if code != 0 || len(out.Result.Budgets) != 2 {
		t.Fatalf("exit %d: %+v", code, out.Result)
	}
	if _, err := os.Stat(base); err != nil {
		t.Fatal(err)
	}
	// The same server against its own baseline does not regress, and a
	// flag replaces the suite's hover budget. The wide noise floor absorbs
	// startup jitter when test packages run in parallel.
	code, out = bench(t, append([]string{"--runs", "2", "--baseline", base, "--noise", "200ms", "--budget", "textDocument/hover=1s", benchSuite, "--"}, lab...)...)
	if code != 0 || len(out.Result.Regressions) != 0 {
		t.Fatalf("exit %d: %+v", code, out.Result)
	}
	for _, b := range out.Result.Budgets {
		if b.Metric == "textDocument/hover" && b.Source != "flag" {
			t.Fatalf("the flag did not replace the suite budget: %+v", out.Result.Budgets)
		}
	}
	// A slow hover regresses against that baseline even with no budget.
	// Startup is compared before every method, so jitter on this single run
	// can put it ahead of hover in the list; look for hover anywhere.
	slow := testkit.LabSpec(t, "slow.hover").Argv
	code, out = bench(t, append([]string{"--runs", "1", "--baseline", base, "--budget", "textDocument/hover=1s", benchSuite, "--"}, slow...)...)
	hoverRegressed := false
	for _, g := range out.Result.Regressions {
		if g.Metric == "textDocument/hover" {
			hoverRegressed = true
		}
	}
	if code != 50 || !hoverRegressed {
		t.Fatalf("exit %d: %+v", code, out.Result.Regressions)
	}
}

func TestBenchCheckWorkloadAndUsage(t *testing.T) {
	code, stdout, stderr := run(append([]string{"bench", "--runs", "1", "--warmup", "0", "--workspace", "../../testdata/check/lab", "--budget", "startup=30s", "--"}, testkit.LabSpec(t).Argv...)...)
	if code != 0 || !strings.Contains(stdout, "check workload: 1 runs after 0 warmup, 1 sessions") || !strings.Contains(stdout, "budget startup p95") {
		t.Fatalf("exit %d\n%s%s", code, stdout, stderr)
	}
	for _, args := range [][]string{
		{"bench", "--budget", "hover", "--", "x"},
		{"bench", "--budget", "textDocument/hover=fast", "--", "x"},
		{"bench", "--runs", "0", "--", "x"},
		{"bench", "--baseline", "../../testdata/bench/hover.yaml", "--", "x"},
		{"bench", "--workspace", ".", benchSuite, "--", "x"},
	} {
		if code, _, _ = run(args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}
