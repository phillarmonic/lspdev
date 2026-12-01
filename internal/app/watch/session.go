// Package watch drives lspdev watch: on every change it rebuilds the
// server, promotes the build only when it succeeds, reruns the chosen
// suites and check against the promoted binary, and prints what changed
// since the last good run.
package watch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	appcheck "github.com/phillarmonic/lspdev/internal/app/check"
	"github.com/phillarmonic/lspdev/internal/buildrun"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/watch"
)

// Ports are what one cycle runs. A nil port is skipped.
type Ports struct {
	// Build rebuilds the server. Nil means the server needs no build,
	// such as one started with go run.
	Build func(ctx context.Context) buildrun.Result
	// Suites runs the scenario suites against the promoted server.
	Suites func(ctx context.Context) (*runner.Result, error)
	// Check runs the zero-authoring check against it.
	Check func(ctx context.Context) (*appcheck.Result, error)
}

// Session is one lspdev watch run.
type Session struct {
	Out io.Writer
	// Now stamps each line; nil means time.Now.
	Now func() time.Time
	// last is the newest run against a promoted build, kept so a failed
	// build can show it and the next run can be compared with it.
	last *Results
	Ports
	// Artifact names the promoted binary in messages.
	Artifact string
	// Cycles counts finished cycles; Promotions the builds promoted.
	Cycles, Promotions int
}

// Results is one run of the suites and check.
type Results struct {
	At     time.Time
	Cases  map[string]runner.Status
	Suites *runner.Counts
	Check  *appcheck.Result
	// Err is why a run could not finish, such as a server that would
	// not start.
	Err error
	// Order keeps the case keys in run order for stable output.
	Order []string
	// Build is the number of the promotion the run tested.
	Build int
}

// Run runs one cycle at once, then one per coalesced batch of changes,
// until ctx ends. A cancelled ctx is a normal end and returns nil.
func (s *Session) Run(ctx context.Context, loop watch.Loop) error {
	s.Cycle(ctx, nil)
	loop.Build = func(ctx context.Context, batch []watch.Event) error {
		s.Cycle(ctx, batch)
		return nil
	}
	err := loop.Run(ctx)
	if errors.Is(err, context.Canceled) {
		s.printf("stopped after %d %s", s.Cycles, plural(s.Cycles, "cycle", "cycles"))
		return nil
	}
	return err
}

// Cycle rebuilds, promotes, and reruns once. A cancelled cycle prints
// nothing more.
func (s *Session) Cycle(ctx context.Context, batch []watch.Event) {
	defer func() { s.Cycles++ }()
	if len(batch) > 0 {
		s.printf("change: %s", describe(batch))
	}
	if s.Build != nil {
		res := s.Build(ctx)
		if ctx.Err() != nil {
			return
		}
		if !res.OK() {
			s.buildFailed(res)
			return
		}
		s.Promotions++
		what := "build ok"
		if res.Promoted {
			what = "build ok, promoted " + s.Artifact
		}
		s.printf("%s (%s)", what, res.Duration.Round(time.Millisecond))
	} else {
		s.Promotions++
	}
	r := s.runAll(ctx)
	if ctx.Err() != nil {
		return
	}
	s.report(r)
	s.last = r
}

func (s *Session) runAll(ctx context.Context) *Results {
	r := &Results{At: s.now(), Build: s.Promotions, Cases: map[string]runner.Status{}}
	var errs []error
	if s.Suites != nil {
		res, err := s.Suites(ctx)
		if res != nil {
			r.Suites = &res.Counts
			for _, su := range res.Suites {
				for _, c := range su.Cases {
					key := fmt.Sprintf("%s: %s [%s@%s]", su.Name, c.Name, c.Client, c.Spec)
					r.Cases[key] = c.Status
					r.Order = append(r.Order, key)
				}
			}
		}
		if err != nil && res == nil {
			errs = append(errs, err)
		}
	}
	if s.Check != nil {
		res, err := s.Check(ctx)
		r.Check = res
		if err != nil && res == nil {
			errs = append(errs, err)
		}
	}
	r.Err = errors.Join(errs...)
	return r
}

func (s *Session) buildFailed(res buildrun.Result) {
	head := fmt.Sprintf("build failed (%s", res.Class)
	if res.ExitCode != 0 {
		head += fmt.Sprintf(", exit %d", res.ExitCode)
	}
	head += fmt.Sprintf(") in %s", res.Duration.Round(time.Millisecond))
	if s.Artifact != "" && s.Promotions > 0 {
		head += fmt.Sprintf("; %s is still build %d", s.Artifact, s.Promotions)
	}
	s.printf("%s", head)
	if res.Err != nil && res.Class != buildrun.ClassNonzero {
		s.indent(res.Err.Error())
	}
	s.indent(tail(res.Log(), 20))
	if s.last != nil {
		s.printf("last results, build %d at %s: %s", s.last.Build, s.last.At.Format(time.TimeOnly), summary(s.last))
	}
}

// report prints a run's totals and, against the last run, the cases that
// started or stopped failing.
func (s *Session) report(r *Results) {
	if r.Err != nil {
		s.printf("run failed: %v", r.Err)
	}
	line := summary(r)
	if s.last != nil {
		if was := summary(s.last); was != line {
			line += " (was " + was + ")"
		}
	}
	s.printf("%s", line)
	var broke, fixed, added []string
	for _, k := range r.Order {
		now := r.Cases[k]
		was, seen := runner.Status(""), false
		if s.last != nil {
			was, seen = s.last.Cases[k]
		}
		switch {
		case s.last == nil:
			if failing(now) {
				broke = append(broke, k)
			}
		case !seen:
			if failing(now) {
				added = append(added, k)
			}
		case failing(now) && !failing(was):
			broke = append(broke, k)
		case !failing(now) && failing(was):
			fixed = append(fixed, k)
		}
	}
	list := func(title string, keys []string) {
		if len(keys) == 0 {
			return
		}
		s.indent(title + ":")
		for _, k := range keys {
			s.indent("  " + k + " " + string(r.Cases[k]))
		}
	}
	if s.last == nil {
		list("failing", broke)
	} else {
		list("newly failing", broke)
		list("new and failing", added)
		list("fixed", fixed)
	}
}

func failing(st runner.Status) bool { return st == runner.Failed || st == runner.Errored }

// summary is a run's totals on one line.
func summary(r *Results) string {
	var parts []string
	if c := r.Suites; c != nil {
		p := fmt.Sprintf("suites %d passed", c.Passed)
		if c.Failed > 0 {
			p += fmt.Sprintf(", %d failed", c.Failed)
		}
		if c.Errored > 0 {
			p += fmt.Sprintf(", %d errored", c.Errored)
		}
		if c.Skipped > 0 {
			p += fmt.Sprintf(", %d skipped", c.Skipped)
		}
		parts = append(parts, p)
	}
	if c := r.Check; c != nil {
		parts = append(parts, fmt.Sprintf("check %d %s, %d %s", c.Counts.Error, plural(c.Counts.Error, "error", "errors"), c.Counts.Warning, plural(c.Counts.Warning, "warning", "warnings")))
	}
	if len(parts) == 0 {
		return "nothing to run"
	}
	return strings.Join(parts, "; ")
}

func describe(batch []watch.Event) string {
	seen := map[string]bool{}
	var paths []string
	for _, e := range batch {
		if !seen[e.Path] {
			seen[e.Path] = true
			paths = append(paths, e.Path)
		}
	}
	if len(paths) <= 3 {
		return strings.Join(paths, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(paths[:3], ", "), len(paths)-3)
}

// tail keeps the last n lines of a build log.
func tail(log string, n int) string {
	lines := strings.Split(strings.TrimRight(log, "\n"), "\n")
	if len(lines) > n {
		lines = append([]string{fmt.Sprintf("... %d earlier lines", len(lines)-n)}, lines[len(lines)-n:]...)
	}
	return strings.Join(lines, "\n")
}

func (s *Session) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Session) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(s.Out, "[%s] %s\n", s.now().Format(time.TimeOnly), fmt.Sprintf(format, args...))
}

func (s *Session) indent(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	for line := range strings.SplitSeq(text, "\n") {
		_, _ = fmt.Fprintf(s.Out, "           %s\n", line)
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
