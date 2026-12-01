package watch

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type builds struct {
	block   chan struct{}
	batches [][]Event
	mu      sync.Mutex
}

func (b *builds) build(ctx context.Context, batch []Event) error {
	b.mu.Lock()
	b.batches = append(b.batches, batch)
	block := b.block
	b.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (b *builds) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.batches)
}

func send(t *testing.T, f *Fake, path string) {
	t.Helper()
	if err := f.Send(t.Context(), Event{Path: path, Op: OpWrite}); err != nil {
		t.Fatal(err)
	}
}

func TestDebounceCoalescesABurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src, b := NewFake(), &builds{}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- Loop{Source: src, Build: b.build, Debounce: 100 * time.Millisecond}.Run(ctx) }()
		for _, p := range []string{"a.go", "b.go", "a.go"} {
			send(t, src, p)
			time.Sleep(50 * time.Millisecond)
		}
		synctest.Wait()
		if b.count() != 0 {
			t.Fatal("built before the burst went quiet")
		}
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		if b.count() != 1 || len(b.batches[0]) != 3 {
			t.Fatalf("batches %v", b.batches)
		}
		// Editor noise and excluded paths start nothing.
		send(t, src, "main.go.swp")
		send(t, src, ".git/index")
		time.Sleep(time.Second)
		synctest.Wait()
		if b.count() != 1 {
			t.Fatalf("noise started a build: %v", b.batches)
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	})
}

func TestChangesDuringABuildStartOneMore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src, b := NewFake(), &builds{block: make(chan struct{})}
		reports := make(chan Report, 4)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			_ = Loop{Source: src, Build: b.build, Debounce: 10 * time.Millisecond, OnReport: func(r Report) { reports <- r }}.Run(ctx)
		}()
		send(t, src, "a.go")
		time.Sleep(20 * time.Millisecond)
		synctest.Wait()
		send(t, src, "b.go")
		send(t, src, "c.go")
		time.Sleep(time.Second)
		synctest.Wait()
		if b.count() != 1 {
			t.Fatal("a second build started while the first ran")
		}
		b.mu.Lock()
		close(b.block)
		b.block = nil
		b.mu.Unlock()
		<-reports
		time.Sleep(20 * time.Millisecond)
		<-reports
		if b.count() != 2 || len(b.batches[1]) != 2 {
			t.Fatalf("batches %v", b.batches)
		}
	})
}

func TestCancelStopsTheBuildAndWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := NewFake()
		started, stopped := make(chan struct{}), make(chan struct{})
		build := func(ctx context.Context, _ []Event) error {
			close(started)
			<-ctx.Done()
			close(stopped)
			return ctx.Err()
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- Loop{Source: src, Build: build, Debounce: time.Millisecond}.Run(ctx) }()
		send(t, src, "a.go")
		<-started
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		select {
		case <-stopped:
		default:
			t.Fatal("Run returned before the build stopped")
		}
	})
}

func TestSkipIgnoresThePromotedArtifact(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src, b := NewFake(), &builds{}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			_ = Loop{Source: src, Build: b.build, Skip: map[string]bool{filepath.Join(filepath.FromSlash("/w"), "server"): true}}.Run(ctx)
		}()
		if err := src.Send(ctx, Event{Root: "/w", Path: "server", Op: OpCreate}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if b.count() != 0 {
			t.Fatal("the artifact started a build")
		}
	})
}

func TestSourceErrorEndsTheLoop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := NewFake()
		boom := errors.New("watcher overflow")
		done := make(chan error, 1)
		go func() { done <- Loop{Source: src}.Run(t.Context()) }()
		if err := src.Fail(t.Context(), boom); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, boom) {
			t.Fatal(err)
		}
	})
}
