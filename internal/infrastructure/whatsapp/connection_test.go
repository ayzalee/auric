package whatsapp

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"auric/internal/domain/session"
)

func testLogger() *slog.Logger { return slog.Default() }

func TestConnectionManagerLoggedInRestoresWithoutQR(t *testing.T) {
	eng := newFakeEngine(true) // already paired
	var got []Event
	mgr := NewConnectionManager(eng, session.New(), session.DefaultBackoff(), testLogger(), func(_ context.Context, ev Event) { got = append(got, ev) })
	if err := mgr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if mgr.State() != session.StateConnected {
		t.Fatalf("state = %q, want connected", mgr.State())
	}
	if eng.connectCalls != 1 {
		t.Fatalf("connect calls = %d, want 1", eng.connectCalls)
	}
	for _, ev := range got {
		if ev.Kind == EventQR {
			t.Fatalf("unexpected QR event for a logged-in device")
		}
	}
	if err := mgr.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if mgr.State() != session.StateDisconnected {
		t.Fatalf("state after shutdown = %q, want disconnected", mgr.State())
	}
}

func TestConnectionManagerNotLoggedInAwaitingPairing(t *testing.T) {
	eng := newFakeEngine(false)
	var mu sync.Mutex
	var got []Event
	mgr := NewConnectionManager(eng, session.New(), session.DefaultBackoff(), testLogger(), func(_ context.Context, ev Event) {
		mu.Lock()
		got = append(got, ev)
		mu.Unlock()
	})
	if err := mgr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if mgr.State() != session.StateAwaitingPairing {
		t.Fatalf("state = %q, want awaiting_pairing", mgr.State())
	}
	// QR codes were forwarded through onEvent (forwarding runs in a
	// goroutine, so poll briefly).
	sawQR := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		for _, ev := range got {
			if ev.Kind == EventQR && ev.QRCode == "qr-1" {
				sawQR = true
			}
		}
		mu.Unlock()
		if sawQR {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !sawQR {
		t.Fatalf("no QR event forwarded, got %v", got)
	}
	// Pairing completes: PairSuccess then Connected.
	eng.emit(Event{Kind: EventPairSuccess, At: time.Now()})
	eng.emit(Event{Kind: EventConnected, At: time.Now()})
	if mgr.State() != session.StateConnected {
		t.Fatalf("state after Connected = %q, want connected", mgr.State())
	}
	if err := mgr.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

func TestConnectionManagerTransientDisconnectReconnects(t *testing.T) {
	eng := newFakeEngine(true)
	bo := session.DefaultBackoff()
	bo.Base = time.Millisecond // keep the test fast
	bo.Max = 10 * time.Millisecond
	mgr := NewConnectionManager(eng, session.New(), bo, testLogger(), nil)
	if err := mgr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	// Simulate a transient server-side disconnect.
	eng.setConnected(false)
	eng.emit(Event{Kind: EventDisconnected, Reason: "disconnected", At: time.Now()})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if mgr.State() == session.StateConnected && eng.IsConnected() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if mgr.State() != session.StateConnected {
		t.Fatalf("state = %q, want connected after reconnect", mgr.State())
	}
	if eng.connectCalls < 2 {
		t.Fatalf("connect calls = %d, want >= 2 (initial + reconnect)", eng.connectCalls)
	}
	if err := mgr.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

func TestConnectionManagerPermanentDisconnectFails(t *testing.T) {
	eng := newFakeEngine(true)
	mgr := NewConnectionManager(eng, session.New(), session.DefaultBackoff(), testLogger(), nil)
	if err := mgr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	eng.setConnected(false)
	eng.emit(Event{Kind: EventDisconnected, Reason: "permanent: stream_replaced", At: time.Now()})
	if mgr.State() != session.StateFailed {
		t.Fatalf("state = %q, want failed after permanent disconnect", mgr.State())
	}
	if eng.connectCalls != 1 {
		t.Fatalf("connect calls = %d, want 1 (no reconnect after permanent disconnect)", eng.connectCalls)
	}
	eng.emit(Event{Kind: EventLoggedOut, Reason: "logged out", At: time.Now()})
	if mgr.State() != session.StateFailed {
		t.Fatalf("state = %q, want failed after logged out", mgr.State())
	}
	if err := mgr.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if mgr.State() != session.StateDisconnected {
		t.Fatalf("state after shutdown = %q, want disconnected", mgr.State())
	}
}

func TestConnectionManagerReconnectExhaustionFails(t *testing.T) {
	eng := newFakeEngine(true)
	eng.setConnectErr(errors.New("boom"))
	bo := session.DefaultBackoff()
	bo.Base = time.Millisecond
	bo.Max = 5 * time.Millisecond
	bo.MaxAttempts = 2
	mgr := NewConnectionManager(eng, session.New(), bo, testLogger(), nil)
	// First Connect fails outright (engine down): Failed.
	if err := mgr.Connect(context.Background()); err == nil {
		t.Fatalf("Connect with failing engine: got nil error, want one")
	}
	if mgr.State() != session.StateFailed {
		t.Fatalf("state = %q, want failed", mgr.State())
	}

	// Now a connected manager whose reconnects all fail must end in Failed.
	eng2 := newFakeEngine(true)
	mgr2 := NewConnectionManager(eng2, session.New(), bo, testLogger(), nil)
	if err := mgr2.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	eng2.setConnectErr(errors.New("boom"))
	eng2.setConnected(false)
	eng2.emit(Event{Kind: EventDisconnected, Reason: "disconnected", At: time.Now()})
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if mgr2.State() == session.StateFailed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if mgr2.State() != session.StateFailed {
		t.Fatalf("state = %q, want failed after exhausted reconnects", mgr2.State())
	}
	if err := mgr2.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

func TestConnectionManagerShutdownIdempotent(t *testing.T) {
	eng := newFakeEngine(true)
	mgr := NewConnectionManager(eng, session.New(), session.DefaultBackoff(), testLogger(), nil)
	if err := mgr.Shutdown(); err != nil {
		t.Fatalf("Shutdown without Connect: %v", err)
	}
	if err := mgr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if err := mgr.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if err := mgr.Shutdown(); err != nil {
		t.Fatalf("second Shutdown: %v", err)
	}
	if !eng.closed {
		t.Fatalf("engine was not closed by Shutdown")
	}
}

func TestConnectionManagerShutdownWhileAwaitingPairing(t *testing.T) {
	// Regression test: Shutdown used to wait out its 5s grace period
	// while the QR channel was still open, because forwardQR blocked
	// on the channel and the channel only closes on disconnect.
	eng := newFakeEngine(false)
	eng.qrNeverClose = true
	mgr := NewConnectionManager(eng, session.New(), session.DefaultBackoff(), testLogger(), nil)
	if err := mgr.Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if mgr.State() != session.StateAwaitingPairing {
		t.Fatalf("state = %q, want awaiting_pairing", mgr.State())
	}
	start := time.Now()
	if err := mgr.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Shutdown took %v with an open QR channel, want < 2s", elapsed)
	}
	if mgr.State() != session.StateDisconnected {
		t.Fatalf("state after shutdown = %q, want disconnected", mgr.State())
	}
	if !eng.closed {
		t.Fatalf("engine was not closed by Shutdown")
	}
}
