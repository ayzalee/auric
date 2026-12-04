// Package events routes inbound WhatsApp events to a handler with
// per-chat ordering and backpressure.
//
// Design:
//   - Enqueue BLOCKS when the queues are full and returns ctx.Err() if
//     the caller's context is cancelled. It NEVER drops an event: there
//     is no drop path. The only ways an event does not reach the handler
//     are a caller-context cancellation (returned as an error) or an
//     Enqueue after Stop (returned as ErrProcessorStopped).
//   - Per-chat ordering: events are routed by ChatID (empty ChatID goes
//     to the "system" lane) to a per-chat worker. Each worker processes
//     its lane sequentially, so events for one chat are handled in
//     enqueue order. Different chats have different workers and run in
//     parallel.
//   - Backpressure is two-level: a global semaphore bounded by
//     queueSize limits the total number of events accepted but not yet
//     processed, and each per-chat worker channel is bounded by
//     perChatQueueSize. Enqueue blocks on either.
//   - Handler errors are logged at Error level with the event's kind,
//     chat, and message id (when present). They are not silently
//     dropped: the error is visible in logs and, for the synchronous
//     path, returned to the caller.
//   - ProcessSync calls the handler directly and returns its error.
//     The WhatsApp adapter uses this path so it can ACK a message only
//     after durable persistence.
//   - Stop stops accepting new events, signals workers to drain their
//     queued events, and waits up to stopDrainTimeout (10s). If the
//     deadline expires it logs an error and returns rather than
//     blocking forever; already-accepted events may still be in flight.
//
// Deviation from the Phase 1 contract, recorded here: the contract's
// Handler signature takes whatsapp.Event from
// internal/infrastructure/whatsapp, a package owned by the engine agent
// that does not exist yet in this foundations slice. To keep this
// package buildable and free of a dependency on a not-yet-written
// package, Event is defined here with exactly the contract's fields
// (Kind, Message, Receipt, ChatID, QRCode, Reason, At) using domain
// types. When the whatsapp package lands, a one-line adapter converting
// whatsapp.Event to events.Event (or a type alias) connects the two;
// the ordering/backpressure semantics in this file do not change.
package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"auric/internal/domain/message"
)

// stopDrainTimeout bounds how long Stop waits for queued events.
const stopDrainTimeout = 10 * time.Second

// Kind is the kind of an inbound event.
type Kind string

const (
	KindMessage      Kind = "message"
	KindReceipt      Kind = "receipt"
	KindPresence     Kind = "presence"
	KindConnected    Kind = "connected"
	KindDisconnected Kind = "disconnected"
	KindLoggedOut    Kind = "logged_out"
	KindQR           Kind = "qr"
	KindPairSuccess  Kind = "pair_success"
	KindHistorySync  Kind = "history_sync"
)

// Event is an inbound event, mirroring the contract's whatsapp.Event.
type Event struct {
	Kind    Kind
	Message *message.Message
	Receipt *message.Receipt
	ChatID  string
	QRCode  string
	Reason  string // for disconnected/logged_out
	At      time.Time
}

// MessageID returns the protocol message id when this is a message
// event, or "" otherwise. Used for error logging.
func (e Event) MessageID() string {
	if e.Message != nil {
		return e.Message.ProtocolID
	}
	return ""
}

// Handler processes one event. Returning an error means the event was
// not durably handled; for ProcessSync the error is returned to the
// caller (the adapter must not ACK in that case).
type Handler func(ctx context.Context, ev Event) error

// ErrProcessorStopped is returned by Enqueue after Stop.
var ErrProcessorStopped = errors.New("events: processor stopped")

// Processor routes events to per-chat workers.
type Processor struct {
	queueSize        int
	perChatQueueSize int
	handler          Handler
	log              *slog.Logger

	mu       sync.RWMutex // guards stopped; held (read) during Enqueue send
	workerMu sync.Mutex
	workers  map[string]*chatWorker
	sem      chan struct{} // global backpressure semaphore
	ctx      context.Context
	done     chan struct{} // closed by Stop: workers drain then exit
	wg       sync.WaitGroup
	stopOnce sync.Once
	stopped  bool
}

type chatWorker struct {
	lane string
	ch   chan Event
}

// New creates a Processor. queueSize bounds total accepted-but-unprocessed
// events; perChatQueueSize bounds each per-chat worker queue. Non-positive
// values are replaced with defaults (100 and 10). A nil handler is
// replaced with a no-op; a nil logger uses slog.Default().
func New(queueSize, perChatQueueSize int, handler Handler, log *slog.Logger) *Processor {
	if queueSize <= 0 {
		queueSize = 100
	}
	if perChatQueueSize <= 0 {
		perChatQueueSize = 10
	}
	if handler == nil {
		handler = func(context.Context, Event) error { return nil }
	}
	if log == nil {
		log = slog.Default()
	}
	return &Processor{
		queueSize:        queueSize,
		perChatQueueSize: perChatQueueSize,
		handler:          handler,
		log:              log,
		workers:          make(map[string]*chatWorker),
		sem:              make(chan struct{}, queueSize),
		done:             make(chan struct{}),
	}
}

// Start records ctx as the context passed to the handler for queued
// events. It is idempotent; the first call wins. Enqueue also works
// before Start (with a background context) so tests and callers that
// enqueue immediately do not fail.
func (p *Processor) Start(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ctx == nil && ctx != nil {
		p.ctx = ctx
	}
}

func (p *Processor) handlerContext() context.Context {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.ctx != nil {
		return p.ctx
	}
	return context.Background()
}

func laneFor(ev Event) string {
	if ev.ChatID == "" {
		return "system"
	}
	return ev.ChatID
}

func (p *Processor) workerFor(lane string) *chatWorker {
	p.workerMu.Lock()
	defer p.workerMu.Unlock()
	w, ok := p.workers[lane]
	if ok {
		return w
	}
	w = &chatWorker{lane: lane, ch: make(chan Event, p.perChatQueueSize)}
	p.workers[lane] = w
	p.wg.Add(1)
	go p.runWorker(w)
	return w
}

func (p *Processor) runWorker(w *chatWorker) {
	defer p.wg.Done()
	for {
		select {
		case ev, ok := <-w.ch:
			if !ok {
				return
			}
			p.process(w, ev)
		case <-p.done:
			// Drain whatever is already queued, then exit.
			for {
				select {
				case ev := <-w.ch:
					p.process(w, ev)
				default:
					return
				}
			}
		}
	}
}

// process runs the handler for one event, logging (never swallowing)
// errors and panics, and always releasing the semaphore slot.
func (p *Processor) process(w *chatWorker, ev Event) {
	defer func() { <-p.sem }()
	defer func() {
		if r := recover(); r != nil {
			p.log.Error("event handler panicked",
				"kind", ev.Kind, "chat_id", ev.ChatID, "message_id", ev.MessageID(),
				"panic", fmt.Sprint(r))
		}
	}()
	ctx := p.handlerContext()
	if err := p.handler(ctx, ev); err != nil {
		p.log.Error("event handler failed",
			"kind", ev.Kind, "chat_id", ev.ChatID, "message_id", ev.MessageID(),
			"error", err)
	}
}

// Enqueue accepts an event, BLOCKING when the global queue or the
// event's per-chat queue is full, until space frees or ctx is cancelled.
// It never drops an event. It returns ctx.Err() on cancellation and
// ErrProcessorStopped after Stop.
func (p *Processor) Enqueue(ctx context.Context, ev Event) error {
	if ctx == nil {
		ctx = context.Background()
	}
	// Global backpressure first: acquire a slot, or fail on cancel.
	select {
	case p.sem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	// If Stop has already happened, give the slot back and fail.
	// The read lock is held for the whole send so Stop (which takes the
	// write lock before closing done) cannot interleave a drain with
	// this send and lose the event.
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.stopped {
		<-p.sem
		return ErrProcessorStopped
	}
	w := p.workerFor(laneFor(ev))
	select {
	case w.ch <- ev:
		return nil
	case <-ctx.Done():
		<-p.sem
		return ctx.Err()
	}
}

// ProcessSync calls the handler directly and returns its error. The
// adapter uses this path so a message is ACKed only after it has been
// durably persisted.
func (p *Processor) ProcessSync(ctx context.Context, ev Event) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := p.handler(ctx, ev); err != nil {
		p.log.Error("event handler failed (sync)",
			"kind", ev.Kind, "chat_id", ev.ChatID, "message_id", ev.MessageID(),
			"error", err)
		return err
	}
	return nil
}

// Stop stops accepting new events, drains queued events, and returns
// after at most stopDrainTimeout. It is safe to call more than once.
func (p *Processor) Stop() {
	p.stopOnce.Do(func() {
		p.mu.Lock()
		p.stopped = true
		close(p.done)
		p.mu.Unlock()

		done := make(chan struct{})
		go func() {
			p.wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(stopDrainTimeout):
			p.log.Error("event processor stop timed out waiting for workers to drain",
				"timeout", stopDrainTimeout)
		}
	})
}
