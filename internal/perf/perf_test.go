package perf_test

import (
	json "encoding/json/v2"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/phillarmonic/lspdev/internal/app/session"
	"github.com/phillarmonic/lspdev/internal/jsonrpc"
	"github.com/phillarmonic/lspdev/internal/perf"
)

func TestSummarizeUsesNearestRank(t *testing.T) {
	var ds []time.Duration
	for i := 100; i >= 1; i-- {
		ds = append(ds, time.Duration(i)*time.Millisecond)
	}
	s := perf.Summarize(ds)
	want := perf.Summary{
		Count: 100, Min: ms(1), Mean: perf.Duration(50500 * time.Microsecond),
		P50: ms(50), P95: ms(95), P99: ms(99), Max: ms(100),
	}
	if s != want {
		t.Fatalf("got %+v\nwant %+v", s, want)
	}
	if one := perf.Summarize([]time.Duration{7 * time.Millisecond}); one.P50 != ms(7) || one.P99 != ms(7) {
		t.Fatalf("one value: %+v", one)
	}
	if (perf.Summarize(nil) != perf.Summary{}) {
		t.Fatal("nothing measured is not empty")
	}
}

func ms(n int) perf.Duration { return perf.Duration(time.Duration(n) * time.Millisecond) }

// fakeSession plays one session through the collector's tap, with
// latencies made exact by the synctest bubble's clock.
func fakeSession(c *perf.Collector, hover time.Duration) {
	tap, end := c.Begin()
	start := time.Now()
	id := int64(0)
	ev := func(dir jsonrpc.Direction, m *jsonrpc.Message) {
		if tap != nil {
			tap(jsonrpc.Event{Message: m, Direction: dir, Elapsed: time.Since(start)})
		}
	}
	request := func(method string, took time.Duration) {
		id++
		i := jsonrpc.NumberID(id)
		ev(jsonrpc.Outbound, &jsonrpc.Message{JSONRPC: "2.0", ID: &i, Method: method})
		time.Sleep(took)
		ev(jsonrpc.Inbound, &jsonrpc.Message{JSONRPC: "2.0", ID: &i, Result: []byte("null")})
	}
	time.Sleep(30 * time.Millisecond) // connect and initialize
	ev(jsonrpc.Outbound, &jsonrpc.Message{JSONRPC: "2.0", Method: "textDocument/didOpen"})
	time.Sleep(40 * time.Millisecond)
	ev(jsonrpc.Inbound, &jsonrpc.Message{JSONRPC: "2.0", Method: "textDocument/publishDiagnostics"})
	ev(jsonrpc.Inbound, &jsonrpc.Message{JSONRPC: "2.0", Method: "textDocument/publishDiagnostics"})
	request("textDocument/hover", hover)
	request("textDocument/hover", hover)
	end(session.Timing{Connect: 10 * time.Millisecond, Initialize: 20 * time.Millisecond}, nil)
}

func TestCollectorMeasuresEachSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := perf.NewCollector()
		c.Record(false)
		fakeSession(c, time.Second) // warmup, not measured
		c.Record(true)
		for _, hover := range []int{10, 20, 30, 40, 50} {
			fakeSession(c, time.Duration(hover)*time.Millisecond)
		}
		r := c.Report()
		if r.Sessions != 5 || r.Startup.Count != 5 || r.Startup.P50 != ms(30) {
			t.Fatalf("startup %+v over %d sessions", r.Startup, r.Sessions)
		}
		if r.FirstDiagnostics.Count != 5 || r.FirstDiagnostics.Max != ms(40) {
			t.Fatalf("first diagnostics %+v", r.FirstDiagnostics)
		}
		h := r.Methods["textDocument/hover"]
		if h.Count != 10 || h.P50 != ms(30) || h.P95 != ms(50) || h.Max != ms(50) || h.Min != ms(10) {
			t.Fatalf("hover %+v", h)
		}
		b, err := json.Marshal(r)
		if err != nil || !strings.Contains(string(b), `"p95Ms":50`) || !strings.Contains(string(b), `"startup":{"count":5`) {
			t.Fatalf("json %s, %v", b, err)
		}
	})
}

func TestBudgets(t *testing.T) {
	bs, err := perf.ParseBudgets(map[string]string{
		"textDocument/hover": "100ms", "startup:p99": "1s", "peak_rss": "64MiB", "textDocument/definition": "1ms",
	}, "flag")
	if err != nil {
		t.Fatal(err)
	}
	r := &perf.Report{
		Startup: perf.Summary{Count: 1, P99: ms(400)},
		Methods: map[string]perf.Summary{"textDocument/hover": {Count: 3, P95: ms(250)}},
		PeakRSS: 100 << 20,
	}
	got := map[string]perf.Outcome{}
	for _, o := range perf.Check(r, bs) {
		got[o.Metric] = o
	}
	if o := got["textDocument/hover"]; !o.Exceeded || o.Stat != "p95" || o.ActualValue != 250 || o.LimitValue != 100 {
		t.Errorf("hover %+v", o)
	}
	if o := got["startup"]; o.Exceeded || o.Stat != "p99" {
		t.Errorf("startup %+v", o)
	}
	if o := got["peak_rss"]; !o.Exceeded || o.LimitValue != 64<<20 {
		t.Errorf("peak_rss %+v", o)
	}
	if o := got["textDocument/definition"]; o.Measured || o.Exceeded {
		t.Errorf("a method never sent: %+v", o)
	}
	merged := perf.Merge(bs, []perf.Budget{{Metric: "textDocument/hover", Stat: "p95", Limit: int64(time.Second)}})
	if len(merged) != 4 {
		t.Errorf("merge kept %d budgets", len(merged))
	}
	for _, bad := range []map[string]string{
		{"textDocument/hover": "fast"}, {"hover:p42": "1s"}, {"peak_rss:p95": "1MiB"}, {"peak_rss": "lots"}, {":p95": "1s"},
	} {
		if _, err = perf.ParseBudgets(bad, ""); err == nil {
			t.Errorf("%v parsed", bad)
		}
	}
	if n, _ := perf.ParseSize("1.5GB"); n != 1_500_000_000 {
		t.Errorf("1.5GB is %d", n)
	}
}

func TestCompareIgnoresNoise(t *testing.T) {
	base := &perf.Report{
		Startup: perf.Summary{Count: 1, P95: ms(100)},
		Methods: map[string]perf.Summary{
			"textDocument/hover":      {Count: 1, P95: ms(2)},
			"textDocument/completion": {Count: 1, P95: ms(50)},
		},
		PeakRSS: 100 << 20,
	}
	cur := &perf.Report{
		Startup: perf.Summary{Count: 1, P95: ms(110)}, // 10%: within the ratio
		Methods: map[string]perf.Summary{
			"textDocument/hover":      {Count: 1, P95: ms(5)},  // 150%, but 3ms: under the floor
			"textDocument/completion": {Count: 1, P95: ms(80)}, // 60% and 30ms
			"textDocument/definition": {Count: 1, P95: ms(900)},
		},
		PeakRSS: 200 << 20,
	}
	regs := perf.Compare(base, cur, perf.DefaultTolerance)
	if len(regs) != 2 || regs[0].Metric != "textDocument/completion" || regs[0].Change != 0.6 || regs[1].Metric != "peak_rss" {
		t.Fatalf("regressions %+v", regs)
	}
}
