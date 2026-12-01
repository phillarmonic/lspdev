package perf

import (
	"maps"
	"slices"
	"time"
)

// Tolerance is how much worse than a baseline a run may be before it
// counts as a regression. A metric regresses only when it is worse by
// more than Ratio of the baseline and by more than the absolute floor,
// so a 0.4ms answer that becomes 0.6ms is noise, not a 50% regression.
type Tolerance struct {
	// Ratio is the relative allowance, 0.2 for 20%.
	Ratio float64
	// Time is the absolute floor for time metrics.
	Time time.Duration
	// Bytes is the absolute floor for peak_rss.
	Bytes uint64
}

// DefaultTolerance allows 20%, and never flags a change under 5ms or
// 8MiB.
var DefaultTolerance = Tolerance{Ratio: 0.2, Time: 5 * time.Millisecond, Bytes: 8 << 20}

// Regression is a metric that got worse than its baseline by more than
// the tolerance. Values are milliseconds, or bytes for peak_rss.
type Regression struct {
	Metric   string  `json:"metric"`
	Stat     string  `json:"stat,omitzero"`
	Baseline float64 `json:"baseline"`
	Actual   float64 `json:"actual"`
	// Change is the relative change, 0.35 for 35% worse.
	Change float64 `json:"change"`
}

// Compare finds the regressions of cur against base. It compares the p95
// of startup, first diagnostics, and every method both runs measured,
// and peak memory when both recorded it.
func Compare(base, cur *Report, tol Tolerance) []Regression {
	var out []Regression
	times := func(metric string, b, c Summary) {
		if b.Count == 0 || c.Count == 0 {
			return
		}
		bd, cd := time.Duration(b.P95), time.Duration(c.P95)
		if cd-bd > tol.Time && float64(cd) > float64(bd)*(1+tol.Ratio) {
			out = append(out, Regression{Metric: metric, Stat: DefaultStat, Baseline: ms(bd), Actual: ms(cd), Change: change(float64(bd), float64(cd))})
		}
	}
	times(MetricStartup, base.Startup, cur.Startup)
	times(MetricFirstDiagnostics, base.FirstDiagnostics, cur.FirstDiagnostics)
	for _, m := range slices.Sorted(maps.Keys(cur.Methods)) {
		if b, ok := base.Methods[m]; ok {
			times(m, b, cur.Methods[m])
		}
	}
	if b, c := base.PeakRSS, cur.PeakRSS; b > 0 && c > b && c-b > tol.Bytes && float64(c) > float64(b)*(1+tol.Ratio) {
		out = append(out, Regression{Metric: MetricPeakRSS, Baseline: float64(b), Actual: float64(c), Change: change(float64(b), float64(c))})
	}
	return out
}

func change(base, cur float64) float64 {
	if base == 0 {
		return 0
	}
	return (cur - base) / base
}
