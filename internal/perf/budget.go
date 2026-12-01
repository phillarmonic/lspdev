package perf

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Metric names a budget or regression can be about, besides a request
// method such as textDocument/hover.
const (
	MetricStartup          = "startup"
	MetricFirstDiagnostics = "first_diagnostics"
	MetricPeakRSS          = "peak_rss"
)

// DefaultStat is the statistic a budget limits when its key names none.
const DefaultStat = "p95"

// Budget is one limit: a metric, the statistic of it, and the most it
// may be. Limit is nanoseconds for a time and bytes for peak_rss.
type Budget struct {
	Metric string `json:"metric"`
	Stat   string `json:"stat,omitzero"`
	// Source says where the budget came from: a flag, a profile, or a
	// suite file.
	Source string `json:"source,omitzero"`
	Limit  int64  `json:"-"`
}

// ParseBudgets reads budgets written as "metric[:stat]" = "limit", such
// as {"textDocument/hover": "100ms", "startup:p99": "2s", "peak_rss":
// "512MiB"}. A later budget for the same metric and statistic replaces
// an earlier one, so flags can override a profile.
func ParseBudgets(m map[string]string, source string) ([]Budget, error) {
	var out []Budget
	var errs []error
	for _, key := range slices.Sorted(maps.Keys(m)) {
		b, err := ParseBudget(key, m[key])
		if err != nil {
			errs = append(errs, err)
			continue
		}
		b.Source = source
		out = append(out, b)
	}
	return out, errors.Join(errs...)
}

// ParseBudget reads one budget.
func ParseBudget(key, limit string) (Budget, error) {
	metric, stat, _ := strings.Cut(strings.Trim(strings.TrimSpace(key), `"`), ":")
	b := Budget{Metric: metric}
	if metric == "" {
		return b, fmt.Errorf("budget %q names no metric", key)
	}
	if metric == MetricPeakRSS {
		if stat != "" {
			return b, fmt.Errorf("budget %q: peak_rss is one number and takes no statistic", key)
		}
		n, err := ParseSize(limit)
		if err != nil {
			return b, fmt.Errorf("budget %q: %w", key, err)
		}
		b.Limit = n
		return b, nil
	}
	b.Stat = cmp.Or(stat, DefaultStat)
	if _, ok := (Summary{}).Stat(b.Stat); !ok {
		return b, fmt.Errorf("budget %q: unknown statistic %q; use p50, p95, p99, mean, min, or max", key, stat)
	}
	d, err := time.ParseDuration(strings.TrimSpace(limit))
	if err != nil || d <= 0 {
		return b, fmt.Errorf("budget %q: %q is not a positive duration such as 200ms", key, limit)
	}
	b.Limit = int64(d)
	return b, nil
}

// Merge adds budgets over earlier ones, replacing any for the same
// metric and statistic.
func Merge(base []Budget, over ...[]Budget) []Budget {
	out := slices.Clone(base)
	for _, bs := range over {
		for _, b := range bs {
			i := slices.IndexFunc(out, func(o Budget) bool { return o.Metric == b.Metric && o.Stat == b.Stat })
			if i >= 0 {
				out[i] = b
			} else {
				out = append(out, b)
			}
		}
	}
	return out
}

// sizeUnits are the suffixes ParseSize accepts, longest first.
var sizeUnits = []struct {
	suffix string
	n      int64
}{
	{"GiB", 1 << 30},
	{"MiB", 1 << 20},
	{"KiB", 1 << 10},
	{"GB", 1e9},
	{"MB", 1e6},
	{"KB", 1e3},
	{"B", 1},
}

// ParseSize reads a byte count such as 512MiB, 1GB, or 1048576.
func ParseSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	mult := int64(1)
	for _, u := range sizeUnits {
		if num, ok := strings.CutSuffix(s, u.suffix); ok {
			s, mult = strings.TrimSpace(num), u.n
			break
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 {
		return 0, fmt.Errorf("%q is not a positive size such as 512MiB", s)
	}
	return int64(f * float64(mult)), nil
}

// Outcome is a budget checked against a report.
type Outcome struct {
	Budget
	// Limit and Actual are milliseconds for a time and bytes for
	// peak_rss, so JSON reads the same unit for both.
	LimitValue  float64 `json:"limit"`
	ActualValue float64 `json:"actual"`
	// Measured is false when the workload never measured the metric,
	// such as a method it never sent; such a budget does not fail.
	Measured bool `json:"measured"`
	Exceeded bool `json:"exceeded"`
}

// Check judges every budget against the report.
func Check(r *Report, budgets []Budget) []Outcome {
	out := make([]Outcome, 0, len(budgets))
	for _, b := range budgets {
		o := Outcome{Budget: b}
		if b.Metric == MetricPeakRSS {
			o.LimitValue = float64(b.Limit)
			o.Measured = r.PeakRSS > 0
			o.ActualValue = float64(r.PeakRSS)
			o.Exceeded = o.Measured && int64(r.PeakRSS) > b.Limit // #nosec G115 -- a process's memory fits in int64
		} else {
			o.LimitValue = ms(time.Duration(b.Limit))
			if s, ok := r.summary(b.Metric); ok && s.Count > 0 {
				d, _ := s.Stat(b.Stat)
				o.Measured, o.ActualValue = true, ms(d)
				o.Exceeded = int64(d) > b.Limit
			}
		}
		out = append(out, o)
	}
	return out
}

// summary finds the summary of a time metric.
func (r *Report) summary(metric string) (Summary, bool) {
	switch metric {
	case MetricStartup:
		return r.Startup, true
	case MetricFirstDiagnostics:
		return r.FirstDiagnostics, true
	}
	s, ok := r.Methods[metric]
	return s, ok
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
