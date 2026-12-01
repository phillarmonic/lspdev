package watch

import (
	"bytes"
	"context"
	"errors"
	"runtime/pprof"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/phillarmonic/lspdev/internal/buildrun"
	"github.com/phillarmonic/lspdev/internal/scenario/runner"
	"github.com/phillarmonic/lspdev/internal/watch"
)

// script plays back build results and case outcomes, one per cycle.
type script struct {
	builds []buildrun.Result
	runs   [][]runner.Status
	cycle  int
}

func (s *script) ports() Ports {
	return Ports{
		Build: func(context.Context) buildrun.Result {
			r := s.builds[s.cycle]
			if r.Class == buildrun.ClassOK {
				return r
			}
			s.cycle++
			return r
		},
		Suites: func(context.Context) (*runner.Result, error) {
			statuses := s.runs[0]
			s.runs = s.runs[1:]
			s.cycle++
			su := &runner.Suite{Name: "hover"}
			for i, st := range statuses {
				su.Cases = append(su.Cases, &runner.Case{Name: []string{"shows type", "shows docs"}[i], Client: "vscode", Spec: "3.17", Status: st})
			}
			r := &runner.Result{}
			for _, c := range su.Cases {
				switch c.Status {
				case runner.Passed:
					su.Counts.Passed++
				case runner.Failed:
					su.Counts.Failed++
				}
			}
			r.Add(su)
			return r, nil
		},
	}
}

func TestAFailedBuildKeepsTheLastResultsVisible(t *testing.T) {
	ok := buildrun.Result{Class: buildrun.ClassOK, Promoted: true, Duration: time.Second}
	bad := buildrun.Result{Class: buildrun.ClassNonzero, ExitCode: 1, Stderr: "main.go:3: undefined: x\n"}
	sc := &script{
		builds: []buildrun.Result{ok, bad, ok},
		runs:   [][]runner.Status{{runner.Passed, runner.Failed}, {runner.Failed, runner.Passed}},
	}
	var out bytes.Buffer
	s := &Session{Out: &out, Artifact: "bin/server", Ports: sc.ports(), Now: func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }}
	s.Cycle(t.Context(), nil)
	s.Cycle(t.Context(), []watch.Event{{Path: "main.go"}})
	s.Cycle(t.Context(), []watch.Event{{Path: "main.go"}, {Path: "a.go"}})
	want := `[03:04:05] build ok, promoted bin/server (1s)
[03:04:05] suites 1 passed, 1 failed
           failing:
             hover: shows docs [vscode@3.17] failed
[03:04:05] change: main.go
[03:04:05] build failed (nonzero, exit 1) in 0s; bin/server is still build 1
           main.go:3: undefined: x
[03:04:05] last results, build 1 at 03:04:05: suites 1 passed, 1 failed
[03:04:05] change: main.go, a.go
[03:04:05] build ok, promoted bin/server (1s)
[03:04:05] suites 1 passed, 1 failed
           newly failing:
             hover: shows type [vscode@3.17] failed
           fixed:
             hover: shows docs [vscode@3.17] passed
`
	if out.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out.String(), want)
	}
	if s.Promotions != 2 || s.Cycles != 3 {
		t.Errorf("promotions %d cycles %d", s.Promotions, s.Cycles)
	}
}

// TestCtrlCStopsTheLoop cancels a session in the middle of a build and
// checks it returns cleanly, with the build cancelled, on a fake clock.
func TestCtrlCStopsTheLoop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := watch.NewFake()
		cancelled := make(chan struct{})
		builds := 0
		s := &Session{
			Out: &bytes.Buffer{},
			Build: func(ctx context.Context) buildrun.Result {
				builds++
				if builds == 1 {
					return buildrun.Result{Class: buildrun.ClassOK}
				}
				<-ctx.Done()
				close(cancelled)
				return buildrun.Result{Class: buildrun.ClassCanceled, Err: ctx.Err()}
			},
			Suites: func(context.Context) (*runner.Result, error) { return &runner.Result{}, nil },
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- s.Run(ctx, watch.Loop{Source: src, Debounce: 50 * time.Millisecond}) }()
		if err := src.Send(ctx, watch.Event{Path: "main.go"}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		<-cancelled
		if !strings.Contains(s.Out.(*bytes.Buffer).String(), "stopped after 2 cycles") {
			t.Errorf("output:\n%s", s.Out)
		}
	})
}

// TestRunLeaksNoGoroutines runs outside a bubble, so the goroutineleak
// profile sees the real scheduler.
func TestRunLeaksNoGoroutines(t *testing.T) {
	profile := pprof.Lookup("goroutineleak")
	if profile == nil {
		t.Fatal("goroutineleak profile unavailable")
	}
	src := watch.NewFake()
	s := &Session{
		Out: &bytes.Buffer{},
		Build: func(ctx context.Context) buildrun.Result {
			<-ctx.Done()
			return buildrun.Result{Class: buildrun.ClassCanceled}
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, watch.Loop{Source: src, Debounce: time.Millisecond}) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := profile.WriteTo(&buf, 1); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "internal/watch.") || strings.Contains(buf.String(), "app/watch.") {
		t.Errorf("leaked goroutines:\n%s", buf.String())
	}
}
