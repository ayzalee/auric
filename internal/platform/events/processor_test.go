package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"auric/internal/domain/message"
)

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(discardWriter{}, nil)) }

type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }

func msgEvent(chat, proto string) Event {
	return Event{
		Kind:    KindMessage,
		ChatID:  chat,
		Message: &message.Message{ProtocolID: proto, ChatID: chat, Type: message.TypeText, Body: proto},
		At:      time.Now(),
	}
}

// fakeHandler records events in order, optionally blocking.
type fakeHandler struct {
	mu      sync.Mutex
	events  []Event
	started chan struct{} // closed on first call, if set
	release chan struct{} // handler blocks until closed, if set
}

func (f *fakeHandler) handle(ctx context.Context, ev Event) error {
	if f.started != nil {
		select {
		case <-f.started:
		default:
			close(f.started)
		}
	}
	if f.release != nil {
		select {
		case <-f.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	f.events = append(f.events, ev)
	f.mu.Unlock()
	return nil
}

func (f *fakeHandler) ids() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.events))
	for i, ev := range f.events {
		out[i] = ev.MessageID()
	}
	return out
}

func TestOrderingWithinChatPreserved(t *testing.T) {
	f := &fakeHandler{}
	p := New(100, 10, f.handle, discardLogger())
	p.Start(context.Background())
	defer p.Stop()
	ctx := context.Background()
	for i := 0; i < 20; i++ {
		if err := p.Enqueue(ctx, msgEvent("chat-a", fmt.Sprintf("p-%02d", i))); err != nil {
			t.Fatalf("Enqueue %d: %v", i, err)
		}
	}
	p.Stop()
	got := f.ids()
	if len(got) != 20 {
		t.Fatalf("handled %d events, want 20", len(got))
	}
	for i, id := range got {
		if want := fmt.Sprintf("p-%02d", i); id != want {
			t.Fatalf("event %d = %q, want %q (order not preserved)", i, id, want)
		}
	}
}

func TestDifferentChatsInterleave(t *testing.T) {
	// Chat A handler blocks until released; chat B events must still
	// be processed in parallel rather than waiting behind A.
	releaseA := make(chan struct{})
	var mu sync.Mutex
	var seen []string
	handler := func(ctx context.Context, ev Event) error {
		if ev.ChatID == "chat-a" {
			<-releaseA
		}
		mu.Lock()
		seen = append(seen, ev.MessageID())
		mu.Unlock()
		return nil
	}
	p := New(100, 10, handler, discardLogger())
	p.Start(context.Background())
	defer p.Stop()
	ctx := context.Background()
	if err := p.Enqueue(ctx, msgEvent("chat-a", "a-1")); err != nil {
		t.Fatalf("Enqueue a-1: %v", err)
	}
	// Give A's worker a moment to pick the event up and block.
	time.Sleep(100 * time.Millisecond)
	if err := p.Enqueue(ctx, msgEvent("chat-b", "b-1")); err != nil {
		t.Fatalf("Enqueue b-1: %v", err)
	}
	// B must be handled while A is still blocked.
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		done := len(seen) == 1 && seen[0] == "b-1"
		mu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("chat-b event not handled while chat-a blocked; seen=%v", seen)
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(releaseA)
	p.Stop()
}

func TestFullQueueBlocksRatherThanDrops(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	f := &fakeHandler{started: started, release: release}
	// queueSize=2, perChatQueueSize=1: one event in flight, one queued.
	p := New(2, 1, f.handle, discardLogger())
	p.Start(context.Background())
	closeRelease := sync.OnceFunc(func() { close(release) })
	defer func() { closeRelease(); p.Stop() }()
	ctx := context.Background()
	if err := p.Enqueue(ctx, msgEvent("chat-a", "p-1")); err != nil {
		t.Fatalf("Enqueue p-1: %v", err)
	}
	<-started // handler is now blocked on release
	// Second enqueue fills the per-chat queue (worker busy + buffer 1
	// is free, so this lands in the buffer).
	if err := p.Enqueue(ctx, msgEvent("chat-a", "p-2")); err != nil {
		t.Fatalf("Enqueue p-2: %v", err)
	}
	// Third enqueue must BLOCK (global queue full), not drop or error.
	blocked := make(chan error, 1)
	go func() { blocked <- p.Enqueue(ctx, msgEvent("chat-a", "p-3")) }()
	select {
	case err := <-blocked:
		t.Fatalf("third Enqueue returned %v while queue full; want it to block", err)
	case <-time.After(300 * time.Millisecond):
		// Still blocked: correct backpressure behaviour.
	}
	// Cancelling the context must unblock it with an error, not a drop.
	cancelCtx, cancel := context.WithCancel(ctx)
	cancelled := make(chan error, 1)
	go func() { cancelled <- p.Enqueue(cancelCtx, msgEvent("chat-a", "p-4")) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-cancelled:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled Enqueue error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled Enqueue did not return")
	}
	// Release the handler: the blocked third enqueue and p-2 must now
	// both be processed (nothing dropped).
	closeRelease()
	select {
	case err := <-blocked:
		if err != nil {
			t.Fatalf("third Enqueue after release: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("third Enqueue did not complete after release")
	}
	p.Stop()
	if got := f.ids(); len(got) != 3 {
		t.Fatalf("handled %v, want 3 events p-1,p-2,p-3 (nothing dropped)", got)
	}
}

func TestStopDrainsQueuedEvents(t *testing.T) {
	f := &fakeHandler{}
	p := New(100, 10, f.handle, discardLogger())
	p.Start(context.Background())
	ctx := context.Background()
	for i := 0; i < 10; i++ {
		if err := p.Enqueue(ctx, msgEvent("chat-a", fmt.Sprintf("p-%d", i))); err != nil {
			t.Fatalf("Enqueue %d: %v", i, err)
		}
	}
	p.Stop()
	if got := len(f.ids()); got != 10 {
		t.Fatalf("after Stop, handled %d events, want 10 (drain)", got)
	}
	// Enqueue after Stop must fail, not silently drop.
	if err := p.Enqueue(ctx, msgEvent("chat-a", "late")); err == nil {
		t.Error("Enqueue after Stop = nil error, want error")
	}
	p.Stop() // second Stop must not panic or hang
}

func TestProcessSync(t *testing.T) {
	called := false
	p := New(10, 10, func(ctx context.Context, ev Event) error {
		called = true
		return nil
	}, discardLogger())
	if err := p.ProcessSync(context.Background(), msgEvent("chat-a", "p-1")); err != nil {
		t.Fatalf("ProcessSync: %v", err)
	}
	if !called {
		t.Error("ProcessSync did not call handler")
	}

	wantErr := errors.New("persist failed")
	p2 := New(10, 10, func(ctx context.Context, ev Event) error { return wantErr }, discardLogger())
	if err := p2.ProcessSync(context.Background(), msgEvent("chat-a", "p-1")); !errors.Is(err, wantErr) {
		t.Fatalf("ProcessSync error = %v, want %v", err, wantErr)
	}
}

func TestSystemLaneForEmptyChatID(t *testing.T) {
	f := &fakeHandler{}
	p := New(100, 10, f.handle, discardLogger())
	p.Start(context.Background())
	defer p.Stop()
	if err := p.Enqueue(context.Background(), Event{Kind: KindConnected, At: time.Now()}); err != nil {
		t.Fatalf("Enqueue system event: %v", err)
	}
	p.Stop()
	f.mu.Lock()
	n := len(f.events)
	f.mu.Unlock()
	if n != 1 {
		t.Fatalf("handled %d system events, want 1", n)
	}
}
