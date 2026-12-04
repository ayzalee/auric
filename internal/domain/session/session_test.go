package session

import (
	"testing"
	"time"
)

func TestStateMachineInitialState(t *testing.T) {
	m := New()
	if got := m.State(); got != StateDisconnected {
		t.Fatalf("initial state = %q, want %q", got, StateDisconnected)
	}
}

func TestStateMachineAllowedTransitions(t *testing.T) {
	// Every allowed transition from the contract, exercised end to end.
	allowed := map[State][]State{
		StateDisconnected:    {StateInitializing, StateShuttingDown},
		StateInitializing:    {StateConnecting, StateFailed, StateShuttingDown},
		StateConnecting:      {StateAwaitingPairing, StateConnected, StateReconnecting, StateFailed, StateShuttingDown},
		StateAwaitingPairing: {StateConnected, StateFailed, StateShuttingDown},
		StateConnected:       {StateReconnecting, StateFailed, StateShuttingDown},
		StateReconnecting:    {StateConnecting, StateFailed, StateShuttingDown},
		StateFailed:          {StateInitializing, StateShuttingDown},
		// StateShuttingDown has no Transition exits; FinishShutdown only.
	}
	for from, tos := range allowed {
		for _, to := range tos {
			m := machineInState(t, from)
			if !m.CanTransition(to) {
				t.Errorf("CanTransition(%q -> %q) = false, want true", from, to)
			}
			if err := m.Transition(to); err != nil {
				t.Errorf("Transition(%q -> %q) error: %v", from, to, err)
			}
			if got := m.State(); got != to {
				t.Errorf("after Transition(%q -> %q), state = %q", from, to, got)
			}
		}
	}
}

// machineInState builds a machine in the given state by walking a legal
// path from Disconnected.
func machineInState(t *testing.T, s State) *StateMachine {
	t.Helper()
	m := New()
	if s == StateDisconnected {
		return m
	}
	// Legal paths from Disconnected to each state.
	path := map[State][]State{
		StateInitializing:    {StateInitializing},
		StateConnecting:      {StateInitializing, StateConnecting},
		StateAwaitingPairing: {StateInitializing, StateConnecting, StateAwaitingPairing},
		StateConnected:       {StateInitializing, StateConnecting, StateConnected},
		StateReconnecting:    {StateInitializing, StateConnecting, StateReconnecting},
		StateFailed:          {StateInitializing, StateFailed},
		StateShuttingDown:    {StateShuttingDown},
	}[s]
	if path == nil {
		t.Fatalf("no test path to state %q", s)
	}
	for _, step := range path {
		if err := m.Transition(step); err != nil {
			t.Fatalf("setup transition to %q: %v", step, err)
		}
	}
	return m
}

func TestStateMachineInvalidTransitions(t *testing.T) {
	invalid := []struct{ from, to State }{
		{StateDisconnected, StateConnected},
		{StateDisconnected, StateConnecting},
		{StateDisconnected, StateFailed},
		{StateDisconnected, StateDisconnected},
		{StateInitializing, StateAwaitingPairing},
		{StateInitializing, StateConnected},
		{StateInitializing, StateDisconnected},
		{StateConnecting, StateInitializing},
		{StateConnecting, StateDisconnected},
		{StateAwaitingPairing, StateConnecting},
		{StateAwaitingPairing, StateReconnecting},
		{StateAwaitingPairing, StateInitializing},
		{StateConnected, StateConnecting},
		{StateConnected, StateInitializing},
		{StateConnected, StateAwaitingPairing},
		{StateReconnecting, StateConnected},
		{StateReconnecting, StateAwaitingPairing},
		{StateReconnecting, StateDisconnected},
		{StateFailed, StateConnected},
		{StateFailed, StateConnecting},
		{StateFailed, StateDisconnected},
		{StateShuttingDown, StateDisconnected}, // only via FinishShutdown
		{StateShuttingDown, StateConnected},
		{StateShuttingDown, StateInitializing},
		{StateDisconnected, State("bogus")},
	}
	for _, tc := range invalid {
		m := machineInState(t, tc.from)
		if m.CanTransition(tc.to) {
			t.Errorf("CanTransition(%q -> %q) = true, want false", tc.from, tc.to)
		}
		if err := m.Transition(tc.to); err == nil {
			t.Errorf("Transition(%q -> %q) = nil error, want error", tc.from, tc.to)
		}
		if got := m.State(); got != tc.from {
			t.Errorf("failed Transition(%q -> %q) changed state to %q", tc.from, tc.to, got)
		}
	}
}

func TestStateMachineFinishShutdown(t *testing.T) {
	m := machineInState(t, StateShuttingDown)
	if err := m.FinishShutdown(); err != nil {
		t.Fatalf("FinishShutdown from ShuttingDown: %v", err)
	}
	if got := m.State(); got != StateDisconnected {
		t.Fatalf("after FinishShutdown state = %q, want disconnected", got)
	}
	// Terminal: from Disconnected we can initialise again.
	if err := m.Transition(StateInitializing); err != nil {
		t.Fatalf("Transition after shutdown: %v", err)
	}

	for _, from := range []State{StateDisconnected, StateConnected, StateFailed} {
		m := machineInState(t, from)
		if err := m.FinishShutdown(); err == nil {
			t.Errorf("FinishShutdown from %q = nil error, want error", from)
		}
	}
}

func TestBackoffDefaults(t *testing.T) {
	b := DefaultBackoff()
	if b.Base != time.Second || b.Max != 60*time.Second || b.Factor != 2 || b.MaxAttempts != 10 || b.Jitter != 0.25 {
		t.Fatalf("defaults = %+v, want Base 1s Max 60s Factor 2 MaxAttempts 10 Jitter 0.25", b)
	}
}

func TestBackoffGrowthAndCap(t *testing.T) {
	b := &Backoff{Base: time.Second, Max: 60 * time.Second, Factor: 2, MaxAttempts: 10, Jitter: 0}
	// No jitter: exact exponential growth, then capped at Max.
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second, 60 * time.Second, 60 * time.Second, 60 * time.Second}
	for i, w := range want {
		if got := b.NextDelay(i); got != w {
			t.Errorf("NextDelay(%d) = %v, want %v", i, got, w)
		}
	}
	// Very large attempt never exceeds Max.
	if got := b.NextDelay(100); got != 60*time.Second {
		t.Errorf("NextDelay(100) = %v, want 60s", got)
	}
	// Negative attempt treated as 0.
	if got := b.NextDelay(-3); got != time.Second {
		t.Errorf("NextDelay(-3) = %v, want 1s", got)
	}
}

func TestBackoffJitterBounds(t *testing.T) {
	b := DefaultBackoff()
	// attempt 2: nominal 4s, jitter +/-25% => [3s, 5s].
	for i := 0; i < 200; i++ {
		got := b.NextDelay(2)
		if got < 3*time.Second || got > 5*time.Second {
			t.Fatalf("NextDelay(2) = %v, want within [3s, 5s]", got)
		}
	}
	// attempt 0: nominal 1s => [750ms, 1250ms].
	for i := 0; i < 200; i++ {
		got := b.NextDelay(0)
		if got < 750*time.Millisecond || got > 1250*time.Millisecond {
			t.Fatalf("NextDelay(0) = %v, want within [750ms, 1250ms]", got)
		}
	}
	// Jitter never pushes the delay past Max.
	for i := 0; i < 200; i++ {
		if got := b.NextDelay(20); got > 60*time.Second {
			t.Fatalf("NextDelay(20) = %v, want <= 60s", got)
		}
	}
}

func TestBackoffResetAndMaxAttempts(t *testing.T) {
	b := DefaultBackoff()
	_ = b.NextDelay(4)
	if got := b.Attempts(); got != 4 {
		t.Fatalf("Attempts() = %d, want 4", got)
	}
	b.Reset()
	if got := b.Attempts(); got != 0 {
		t.Fatalf("Attempts() after Reset = %d, want 0", got)
	}
	if b.Exceeded(9) {
		t.Error("Exceeded(9) = true, want false")
	}
	if !b.Exceeded(10) {
		t.Error("Exceeded(10) = false, want true")
	}
	if !b.Exceeded(11) {
		t.Error("Exceeded(11) = false, want true")
	}
}
