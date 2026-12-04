package session

import (
	"math"
	"math/rand/v2"
	"sync"
	"time"
)

// Backoff is a capped exponential backoff with jitter for reconnects.
// It is both the configuration (exported fields) and the attempt
// counter: NextDelay records the attempt it was called with, and Reset
// clears the counter. After MaxAttempts consecutive failures the
// connection manager must move the state machine to Failed.
type Backoff struct {
	Base        time.Duration // 1s
	Max         time.Duration // 60s
	Factor      float64       // 2
	MaxAttempts int           // 10
	Jitter      float64       // 0.25: delay varies by +/-25%

	mu       sync.Mutex
	attempts int
}

// DefaultBackoff returns the contract defaults:
// Base 1s, Max 60s, Factor 2, MaxAttempts 10, Jitter 0.25.
func DefaultBackoff() *Backoff {
	return &Backoff{
		Base:        time.Second,
		Max:         60 * time.Second,
		Factor:      2,
		MaxAttempts: 10,
		Jitter:      0.25,
	}
}

// Attempts returns the most recent attempt number passed to NextDelay,
// or 0 after Reset.
func (b *Backoff) Attempts() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.attempts
}

// Reset clears the consecutive-failure attempt counter.
func (b *Backoff) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.attempts = 0
}

// NextDelay returns the delay before the given attempt (0-based:
// attempt 0 waits ~Base). The uncapped delay is Base * Factor^attempt,
// jitter of +/-Jitter is applied, and the result is capped at Max, so
// the returned delay never exceeds Max. Attempts below 0 are treated
// as 0. The jitter uses a concurrency-safe random source, so two calls
// with the same attempt may return different values within the bounds.
func (b *Backoff) NextDelay(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	b.mu.Lock()
	b.attempts = attempt
	b.mu.Unlock()

	base := b.Base
	if base <= 0 {
		base = time.Second
	}
	max := b.Max
	if max <= 0 {
		max = 60 * time.Second
	}
	factor := b.Factor
	if factor <= 0 {
		factor = 2
	}
	jitter := b.Jitter
	if jitter < 0 {
		jitter = 0
	}
	if jitter > 1 {
		jitter = 1
	}

	delay := float64(base) * math.Pow(factor, float64(attempt))
	if jitter > 0 {
		// Uniform in [1-jitter, 1+jitter].
		delay *= 1 + (rand.Float64()*2-1)*jitter
	}
	if delay > float64(max) {
		delay = float64(max)
	}
	if delay < 0 {
		delay = 0
	}
	return time.Duration(delay)
}

// Exceeded reports whether attempt has reached MaxAttempts.
func (b *Backoff) Exceeded(attempt int) bool {
	maxAttempts := b.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 10
	}
	return attempt >= maxAttempts
}
