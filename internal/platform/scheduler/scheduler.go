// Package scheduler runs recurring background jobs on a ticker. Jobs
// are plain functions; the scheduler owns their lifecycle only. In
// Phase 1 exactly one job is wired by bootstrap: a 5-minute
// session-health log.
package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// JobFunc is a scheduled job. It receives the scheduler's run context,
// which is cancelled on Stop. A job must return promptly; a slow job
// delays only its own next tick, never other jobs, because each job
// runs in its own goroutine.
type JobFunc func(ctx context.Context)

type job struct {
	name     string
	interval time.Duration
	fn       JobFunc
}

// Scheduler holds registered jobs and runs them until Stop.
type Scheduler struct {
	log *slog.Logger

	mu      sync.Mutex
	jobs    map[string]*job
	running bool
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// New returns a Scheduler that has no jobs yet.
func New(log *slog.Logger) *Scheduler {
	if log == nil {
		log = slog.Default()
	}
	return &Scheduler{log: log, jobs: make(map[string]*job)}
}

// Add registers a job. interval must be positive. Registering a job
// with a name that already exists returns an error. Add works before
// or after Start: a job added while the scheduler is running starts
// immediately.
func (s *Scheduler) Add(name string, interval time.Duration, fn JobFunc) error {
	if name == "" {
		return fmt.Errorf("scheduler: job name must not be empty")
	}
	if interval <= 0 {
		return fmt.Errorf("scheduler: job %q interval must be positive", name)
	}
	if fn == nil {
		return fmt.Errorf("scheduler: job %q has a nil function", name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[name]; ok {
		return fmt.Errorf("scheduler: job %q already registered", name)
	}
	j := &job{name: name, interval: interval, fn: fn}
	s.jobs[name] = j
	if s.running {
		s.wg.Add(1)
		go s.runJob(s.ctx, j)
	}
	return nil
}

// Start starts every registered job. It is idempotent: a second call
// is a no-op. The jobs run until Stop cancels the context derived from
// ctx.
func (s *Scheduler) Start(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.running = true
	for _, j := range s.jobs {
		s.wg.Add(1)
		go s.runJob(s.ctx, j)
	}
}

// Stop cancels all jobs and waits for them to finish. It is safe to
// call more than once and before Start.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	cancel := s.cancel
	s.mu.Unlock()

	cancel()
	s.wg.Wait()
}

// runJob runs fn once immediately, then once per interval, until ctx is
// done. A panic in fn is recovered and logged so one bad job cannot
// kill the scheduler.
func (s *Scheduler) runJob(ctx context.Context, j *job) {
	defer s.wg.Done()
	ticker := time.NewTicker(j.interval)
	defer ticker.Stop()
	s.runOnce(ctx, j)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runOnce(ctx, j)
		}
	}
}

func (s *Scheduler) runOnce(ctx context.Context, j *job) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Error("scheduled job panicked", "job", j.name, "panic", fmt.Sprint(r))
		}
	}()
	j.fn(ctx)
}
