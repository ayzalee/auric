// Package whatsapp — connection manager.
//
// The ConnectionManager drives the domain/session StateMachine over an
// Engine and owns reconnect policy. The whatsmeow client itself never
// auto-reconnects (EnableAutoReconnect is off in the adapter); all
// reconnects go through here, with capped exponential backoff and
// jitter from domain/session.Backoff.
//
// State flow:
//
//	Disconnected/Failed -> Initializing -> Connecting ->
//	  Connected (already paired: session restored, no QR), or
//	  AwaitingPairing (not logged in: QR codes emitted via onEvent
//	  until PairSuccess, then Connected on the Connected event).
//	A transient disconnect (server-closed websocket) moves
//	Connected -> Reconnecting, retries Connect with backoff, and after
//	MaxAttempts moves to Failed. Permanent disconnects — LoggedOut,
//	StreamReplaced, ClientOutdated, TemporaryBan, ConnectFailure,
//	which the adapter marks with a "permanent: ..." Reason — move
//	straight to Failed and are never retried.
//	Shutdown moves any state to ShuttingDown, cancels the manager
//	context, disconnects the engine, closes the engine (and its
//	sqlstore), then finishes in Disconnected.
package whatsapp

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"auric/internal/domain/session"
)

// ConnectionManager drives connection lifecycle over an Engine.
type ConnectionManager struct {
	engine  Engine
	sm      *session.StateMachine
	backoff *session.Backoff
	log     *slog.Logger
	// onEvent receives lifecycle events (QR codes, connected,
	// disconnected, logged out, pair success, history sync). It may
	// be nil. It is NOT the persistence handler: message events are
	// delivered to handlers registered on the Engine itself.
	onEvent func(ctx context.Context, ev Event)

	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup // reconnect loop
	loopOn bool
}

// NewConnectionManager builds a manager. sm must start in
// Disconnected (session.New()). backoff may be nil, in which case
// session.DefaultBackoff() is used. The manager registers its
// lifecycle handler on the engine; that handler always returns true
// (lifecycle events need no persistence), so it never withholds the
// persistence ACK.
func NewConnectionManager(engine Engine, sm *session.StateMachine, backoff *session.Backoff, log *slog.Logger, onEvent func(ctx context.Context, ev Event)) *ConnectionManager {
	if sm == nil {
		sm = session.New()
	}
	if backoff == nil {
		backoff = session.DefaultBackoff()
	}
	if log == nil {
		log = slog.Default()
	}
	m := &ConnectionManager{
		engine:  engine,
		sm:      sm,
		backoff: backoff,
		log:     log,
		onEvent: onEvent,
	}
	engine.AddHandler(func(ctx context.Context, ev Event) bool {
		m.handleEngineEvent(ctx, ev)
		return true
	})
	return m
}

// State returns the current connection state.
func (m *ConnectionManager) State() session.State { return m.sm.State() }

// IsLoggedIn reports whether the engine has a paired identity.
func (m *ConnectionManager) IsLoggedIn() bool { return m.engine.IsLoggedIn() }

// Connect starts (or restores) the session. If the engine is already
// connected it is a no-op returning nil. If the device is already
// logged in, Connect restores the session without a QR scan; otherwise
// it obtains a QR channel first, forwards QR codes through onEvent,
// and moves to AwaitingPairing — pairing itself completes
// asynchronously when the phone scans the code, and the Connected
// event moves the machine to Connected.
func (m *ConnectionManager) Connect(ctx context.Context) error {
	switch m.sm.State() {
	case session.StateConnected:
		if m.engine.IsConnected() {
			return nil
		}
		// Socket dropped without a disconnect event: hand over to
		// the reconnect loop, which retries with backoff.
		m.startReconnectLoop()
		return nil
	case session.StateInitializing, session.StateConnecting, session.StateAwaitingPairing, session.StateReconnecting:
		// A connect (or reconnect loop) is already in progress.
		return nil
	case session.StateShuttingDown:
		return fmt.Errorf("whatsapp: connect: manager is shutting down")
	}
	m.mu.Lock()
	if m.ctx == nil {
		m.ctx, m.cancel = context.WithCancel(context.Background())
	}
	m.mu.Unlock()
	return m.connectLocked(ctx)
}

func (m *ConnectionManager) connectLocked(ctx context.Context) error {
	// Only reachable from Disconnected or Failed (see Connect).
	if st := m.sm.State(); st != session.StateDisconnected && st != session.StateFailed {
		return fmt.Errorf("whatsapp: connect: cannot start from state %q", st)
	}
	if err := m.transition(session.StateInitializing); err != nil {
		return fmt.Errorf("whatsapp: connect: %w", err)
	}
	if err := m.transition(session.StateConnecting); err != nil {
		_ = m.transition(session.StateFailed)
		return fmt.Errorf("whatsapp: connect: %w", err)
	}

	if !m.engine.IsLoggedIn() {
		qrCh, err := m.engine.QRChannel(ctx)
		if err != nil {
			_ = m.transition(session.StateFailed)
			return fmt.Errorf("whatsapp: connect: QR channel: %w", err)
		}
		m.wg.Add(1)
		m.mu.Lock()
		qrCtx := m.ctx
		m.mu.Unlock()
		go m.forwardQR(qrCtx, qrCh)
	}
	if err := m.engine.Connect(ctx); err != nil {
		_ = m.transition(session.StateFailed)
		return fmt.Errorf("whatsapp: connect: %w", err)
	}
	if m.engine.IsLoggedIn() {
		// Restored session (or already paired): the Connected event
		// will confirm, but the socket is up, so report Connected
		// now if the event has not already moved us there.
		_ = m.transition(session.StateConnected)
		m.backoff.Reset()
	} else {
		_ = m.transition(session.StateAwaitingPairing)
	}
	return nil
}

// forwardQR forwards QR codes from the engine to onEvent until the
// channel closes (pairing done, timed out, or failed) or ctx is
// cancelled (shutdown). It MUST watch ctx: the whatsmeow QR channel
// only closes on disconnect, and Shutdown disconnects only after
// this goroutine exits — without the ctx case Shutdown would wait
// out its 5s grace period on every shutdown while awaiting pairing.
func (m *ConnectionManager) forwardQR(ctx context.Context, qrCh <-chan string) {
	defer m.wg.Done()
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case code, ok := <-qrCh:
			if !ok {
				return
			}
			m.emit(Event{Kind: EventQR, QRCode: code, At: time.Now()})
		}
	}
}

// Shutdown gracefully stops the manager: state ShuttingDown, cancel
// the lifecycle context (stops the reconnect loop and QR forwarding),
// disconnect the engine, close the engine (and its sqlstore), then
// Disconnected. It is idempotent.
func (m *ConnectionManager) Shutdown() error {
	cur := m.sm.State()
	if cur == session.StateDisconnected {
		return nil
	}
	if cur == session.StateShuttingDown {
		return nil
	}
	if err := m.transition(session.StateShuttingDown); err != nil {
		return fmt.Errorf("whatsapp: shutdown: %w", err)
	}
	m.mu.Lock()
	cancel := m.cancel
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	// Wait briefly for the reconnect loop to notice cancellation;
	// never block shutdown forever on it.
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		m.log.Warn("whatsapp: shutdown: reconnect loop did not stop in time")
	}
	if err := m.engine.Disconnect(); err != nil {
		m.log.Error("whatsapp: shutdown: engine disconnect failed", "error", err)
	}
	if err := m.engine.Close(); err != nil {
		m.log.Error("whatsapp: shutdown: engine close failed", "error", err)
	}
	if err := m.sm.FinishShutdown(); err != nil {
		return fmt.Errorf("whatsapp: shutdown: %w", err)
	}
	m.mu.Lock()
	m.ctx = nil
	m.cancel = nil
	m.mu.Unlock()
	return nil
}

// handleEngineEvent drives the state machine from adapter events and
// forwards lifecycle events to onEvent. Message/receipt events are
// forwarded too (the transport layer may want them); persistence is
// the processor handler's job, not this manager's.
func (m *ConnectionManager) handleEngineEvent(ctx context.Context, ev Event) {
	switch ev.Kind {
	case EventConnected:
		m.backoff.Reset()
		if m.sm.State() != session.StateConnected {
			_ = m.transition(session.StateConnected)
		}
		m.emit(ev)
	case EventPairSuccess:
		m.emit(ev)
	case EventLoggedOut:
		_ = m.transition(session.StateFailed)
		m.emit(ev)
	case EventDisconnected:
		if strings.HasPrefix(ev.Reason, "permanent:") {
			// Permanent disconnects never reconnect.
			m.log.Warn("whatsapp: permanent disconnect", "reason", ev.Reason)
			_ = m.transition(session.StateFailed)
			m.emit(ev)
			return
		}
		m.emit(ev)
		m.startReconnectLoop()
	case EventQR, EventHistorySync, EventPresence:
		m.emit(ev)
	default:
		// Message/receipt: forward for observers; no state change.
		m.emit(ev)
	}
}

// startReconnectLoop moves Connected -> Reconnecting and retries
// Connect with capped exponential backoff + jitter until the engine
// reconnects, the context is cancelled, or MaxAttempts is exceeded
// (then Failed). Only one loop runs at a time.
func (m *ConnectionManager) startReconnectLoop() {
	m.mu.Lock()
	if m.loopOn {
		m.mu.Unlock()
		return
	}
	if m.sm.State() != session.StateConnected && m.sm.State() != session.StateConnecting && m.sm.State() != session.StateAwaitingPairing {
		m.mu.Unlock()
		return
	}
	if err := m.sm.Transition(session.StateReconnecting); err != nil {
		m.mu.Unlock()
		m.log.Debug("whatsapp: could not enter reconnecting state", "error", err)
		return
	}
	m.loopOn = true
	m.wg.Add(1)
	if m.ctx == nil {
		m.ctx, m.cancel = context.WithCancel(context.Background())
	}
	ctx := m.ctx
	m.mu.Unlock()

	go func() {
		defer func() {
			m.mu.Lock()
			m.loopOn = false
			m.mu.Unlock()
			m.wg.Done()
		}()
		attempt := 0
		for {
			if m.backoff.Exceeded(attempt) {
				m.log.Error("whatsapp: reconnect attempts exhausted", "attempts", attempt)
				_ = m.transition(session.StateFailed)
				return
			}
			delay := m.backoff.NextDelay(attempt)
			m.log.Info("whatsapp: reconnecting", "attempt", attempt+1, "delay", delay)
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			attempt++
			if err := m.reconnectOnce(ctx); err != nil {
				m.log.Warn("whatsapp: reconnect attempt failed", "attempt", attempt, "error", err)
				continue
			}
			return
		}
	}()
}

// reconnectOnce tries a single reconnect. On success it moves
// Reconnecting -> Connecting -> Connected and resets the backoff.
func (m *ConnectionManager) reconnectOnce(ctx context.Context) error {
	if err := m.transition(session.StateConnecting); err != nil {
		return err
	}
	if err := m.engine.Connect(ctx); err != nil {
		// Stay in Reconnecting for the next attempt; Connecting ->
		// Reconnecting is a legal transition.
		_ = m.transition(session.StateReconnecting)
		return err
	}
	_ = m.transition(session.StateConnected)
	m.backoff.Reset()
	return nil
}

// transition moves the state machine, logging (not failing) when the
// transition is illegal — events can arrive in states where the
// textbook transition does not apply (e.g. a duplicate Connected).
func (m *ConnectionManager) transition(to session.State) error {
	if err := m.sm.Transition(to); err != nil {
		m.log.Debug("whatsapp: ignoring invalid transition", "from", m.sm.State(), "to", to, "error", err)
		return err
	}
	m.log.Info("whatsapp: state change", "state", to)
	return nil
}

func (m *ConnectionManager) emit(ev Event) {
	if m.onEvent == nil {
		return
	}
	// Lifecycle events are delivered with a background context, not
	// the manager's lifecycle context: a handler must not fail just
	// because shutdown cancelled that context.
	m.onEvent(context.Background(), ev)
}
