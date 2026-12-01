package watch

import (
	"context"
	"path/filepath"
	"slices"
	"time"
)

// DefaultDebounce is how long the loop waits after the last change before
// it starts a build.
const DefaultDebounce = 200 * time.Millisecond

// BuildFunc runs one coalesced rebuild. A non-nil error does not stop the
// loop: the next change starts another.
type BuildFunc func(ctx context.Context, batch []Event) error

// Report is one finished rebuild attempt.
type Report struct {
	Err   error
	Batch []Event
}

// Loop coalesces file events and runs one build at a time. Changes that
// arrive during a build are kept and start the next build when it ends.
type Loop struct {
	Source   Source
	Build    BuildFunc
	OnReport func(Report)
	// Skip holds absolute paths whose changes never trigger a build, such
	// as the artifact a build promotes.
	Skip     map[string]bool
	Matcher  Matcher
	Debounce time.Duration
}

// Run watches until ctx is cancelled or the source fails. Cancelling ctx
// cancels a build in progress, and Run waits for it to return.
func (l Loop) Run(ctx context.Context) error {
	if l.Source == nil {
		<-ctx.Done()
		return ctx.Err()
	}
	if l.Matcher.empty() {
		l.Matcher = NewMatcher(nil, nil)
	}
	debounce := l.Debounce
	if debounce <= 0 {
		debounce = DefaultDebounce
	}
	var (
		timer     *time.Timer
		fire      <-chan time.Time
		batch     []Event
		building  bool
		buildDone = make(chan Report, 1)
		stopBuild context.CancelFunc
	)
	// A build in progress is cancelled and waited for, so nothing it
	// started outlives Run.
	defer func() {
		if timer != nil {
			timer.Stop()
		}
		if building {
			stopBuild()
			<-buildDone
		}
	}()
	start := func() {
		if l.Build == nil || len(batch) == 0 || building {
			return
		}
		copied := slices.Clone(batch)
		batch = nil
		building = true
		bctx, cancel := context.WithCancel(ctx)
		stopBuild = cancel
		go func() {
			defer cancel()
			buildDone <- Report{Batch: copied, Err: l.Build(bctx, copied)}
		}()
	}
	arm := func() {
		if timer != nil {
			timer.Stop()
		}
		timer = time.NewTimer(debounce)
		fire = timer.C
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err, ok := <-l.Source.Errors():
			if !ok {
				return ctx.Err()
			}
			if err != nil {
				return err
			}
		case ev, ok := <-l.Source.Events():
			if !ok {
				return nil
			}
			if !l.Matcher.Accept(ev.Path) || l.Skip[filepath.Join(ev.Root, ev.Path)] {
				continue
			}
			batch = append(batch, ev)
			if !building {
				arm()
			}
		case <-fire:
			fire = nil
			start()
		case report := <-buildDone:
			building = false
			stopBuild()
			if l.OnReport != nil {
				l.OnReport(report)
			}
			if len(batch) > 0 {
				arm()
			}
		}
	}
}
