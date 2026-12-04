package scheduler

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func TestSchedulerRunsJobAndStops(t *testing.T) {
	s := New(slog.Default())
	var runs atomic.Int32
	if err := s.Add("tick", 20*time.Millisecond, func(context.Context) { runs.Add(1) }); err != nil {
		t.Fatalf("Add: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)
	// One immediate run plus ticker runs.
	deadline := time.Now().Add(2 * time.Second)
	for runs.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if runs.Load() < 3 {
		t.Fatalf("runs = %d, want at least 3", runs.Load())
	}
	s.Stop()
	got := runs.Load()
	time.Sleep(100 * time.Millisecond)
	if runs.Load() != got {
		t.Fatalf("job ran after Stop: %d -> %d", got, runs.Load())
	}
	// Stop is idempotent.
	s.Stop()
}

func TestSchedulerAddValidation(t *testing.T) {
	s := New(slog.Default())
	if err := s.Add("", time.Second, func(context.Context) {}); err == nil {
		t.Fatal("empty name must be rejected")
	}
	if err := s.Add("x", 0, func(context.Context) {}); err == nil {
		t.Fatal("non-positive interval must be rejected")
	}
	if err := s.Add("x", time.Second, nil); err == nil {
		t.Fatal("nil function must be rejected")
	}
	if err := s.Add("ok", time.Second, func(context.Context) {}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := s.Add("ok", time.Second, func(context.Context) {}); err == nil {
		t.Fatal("duplicate name must be rejected")
	}
}

func TestSchedulerJobPanicDoesNotKillOthers(t *testing.T) {
	s := New(slog.Default())
	var goodRuns atomic.Int32
	if err := s.Add("bad", 20*time.Millisecond, func(context.Context) {
		panic("boom")
	}); err != nil {
		t.Fatalf("Add bad: %v", err)
	}
	if err := s.Add("good", 20*time.Millisecond, func(context.Context) { goodRuns.Add(1) }); err != nil {
		t.Fatalf("Add good: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for goodRuns.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if goodRuns.Load() < 2 {
		t.Fatalf("good job runs = %d, want at least 2", goodRuns.Load())
	}
	s.Stop()
}

func TestSchedulerStopBeforeStart(t *testing.T) {
	s := New(slog.Default())
	s.Stop() // must not panic or block
	s.Start(context.Background())
	s.Start(context.Background()) // idempotent
	s.Stop()
}
