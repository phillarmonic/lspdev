// Package perf measures a language server's speed and memory over a
// workload: how long it takes to start, how long until its first
// diagnostics, how long each request method takes, and how much memory
// it peaked at. It checks the result against budgets and against a
// baseline from an earlier run.
//
// The numbers come from watching the session's frames, not from timing
// calls, so they measure whatever workload opens the sessions: a
// scenario suite or the check probe battery.
package perf

import (
	json "encoding/json/v2"
	"math"
	"slices"
	"time"
)

// Duration is a time.Duration that JSON carries as fractional
// milliseconds.
type Duration time.Duration

// MarshalJSON writes milliseconds with microsecond precision.
func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(float64(time.Duration(d).Microseconds()) / 1000)
}

// UnmarshalJSON reads milliseconds.
func (d *Duration) UnmarshalJSON(b []byte) error {
	var ms float64
	if err := json.Unmarshal(b, &ms); err != nil {
		return err
	}
	*d = Duration(time.Duration(math.Round(ms * float64(time.Millisecond))))
	return nil
}

// Summary describes a set of measurements.
type Summary struct {
	Count int      `json:"count"`
	Min   Duration `json:"minMs"`
	Mean  Duration `json:"meanMs"`
	P50   Duration `json:"p50Ms"`
	P95   Duration `json:"p95Ms"`
	P99   Duration `json:"p99Ms"`
	Max   Duration `json:"maxMs"`
}

// Summarize computes a summary. Percentiles use the nearest-rank method,
// so each one is a value that was measured.
func Summarize(ds []time.Duration) Summary {
	if len(ds) == 0 {
		return Summary{}
	}
	s := slices.Clone(ds)
	slices.Sort(s)
	var sum time.Duration
	for _, d := range s {
		sum += d
	}
	return Summary{
		Count: len(s),
		Min:   Duration(s[0]),
		Mean:  Duration(sum / time.Duration(len(s))),
		P50:   Duration(rank(s, 50)),
		P95:   Duration(rank(s, 95)),
		P99:   Duration(rank(s, 99)),
		Max:   Duration(s[len(s)-1]),
	}
}

// rank is the nearest-rank p-th percentile of sorted values.
func rank(sorted []time.Duration, p int) time.Duration {
	i := (p*len(sorted)+99)/100 - 1
	return sorted[max(i, 0)]
}

// Stat picks one statistic by name: p50, p95, p99, mean, min, or max.
func (s Summary) Stat(name string) (time.Duration, bool) {
	v, ok := map[string]Duration{
		"p50": s.P50, "p95": s.P95, "p99": s.P99, "mean": s.Mean, "min": s.Min, "max": s.Max,
	}[name]
	return time.Duration(v), ok
}
