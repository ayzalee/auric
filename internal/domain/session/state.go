// Package session holds the connection state machine and reconnect
// backoff for a WhatsApp session. It has no dependency on the protocol
// adapter: the adapter and connection manager drive it, they do not
// replace it.
package session

import (
	"fmt"
	"sync"
)

// State is a connection lifecycle state.
type State string

const (
	StateDisconnected    State = "disconnected"
	StateInitializing    State = "initializing"
	StateConnecting      State = "connecting"
	StateAwaitingPairing State = "awaiting_pairing"
	StateConnected       State = "connected"
	StateReconnecting    State = "reconnecting"
	StateFailed          State = "failed"
	StateShuttingDown    State = "shutting_down"
)

// allowedTransitions lists every legal transition. ShuttingDown has no
// entry here on purpose: its only exit is Disconnected, via
// FinishShutdown, so a stray Transition(StateDisconnected) from
// ShuttingDown is rejected and the terminal step stays explicit.
var allowedTransitions = map[State]map[State]bool{
	StateDisconnected: {
		StateInitializing: true,
		StateShuttingDown: true,
	},
	StateInitializing: {
		StateConnecting:   true,
		StateFailed:       true,
		StateShuttingDown: true,
	},
	StateConnecting: {
		StateAwaitingPairing: true,
		StateConnected:       true,
		StateReconnecting:    true,
		StateFailed:          true,
		StateShuttingDown:    true,
	},
	StateAwaitingPairing: {
		StateConnected:    true,
		StateFailed:       true,
		StateShuttingDown: true,
	},
	StateConnected: {
		StateReconnecting: true,
		StateFailed:       true,
		StateShuttingDown: true,
	},
	StateReconnecting: {
		StateConnecting:   true,
		StateFailed:       true,
		StateShuttingDown: true,
	},
	StateFailed: {
		StateInitializing: true,
		StateShuttingDown: true,
	},
	StateShuttingDown: {},
}

// StateMachine is a concurrency-safe connection state machine.
// Permanent disconnects (LoggedOut, StreamReplaced, ClientOutdated,
// TemporaryBan, ConnectFailure) must move the machine to Failed, never
// to Reconnecting; callers enforce that by choosing the target state.
type StateMachine struct {
	mu    sync.Mutex
	state State
}

// New returns a StateMachine starting in Disconnected.
func New() *StateMachine {
	return &StateMachine{state: StateDisconnected}
}

// State returns the current state.
func (m *StateMachine) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// CanTransition reports whether a transition to to is allowed from the
// current state.
func (m *StateMachine) CanTransition(to State) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return allowedTransitions[m.state][to]
}

// Transition moves to to if allowed, otherwise returns an error and
// leaves the state unchanged.
func (m *StateMachine) Transition(to State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !allowedTransitions[m.state][to] {
		return fmt.Errorf("session: invalid transition %q -> %q", m.state, to)
	}
	m.state = to
	return nil
}

// FinishShutdown is the only way out of ShuttingDown. It moves the
// machine to Disconnected (terminal) and returns an error from any
// other state.
func (m *StateMachine) FinishShutdown() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != StateShuttingDown {
		return fmt.Errorf("session: FinishShutdown called from %q, want %q", m.state, StateShuttingDown)
	}
	m.state = StateDisconnected
	return nil
}
