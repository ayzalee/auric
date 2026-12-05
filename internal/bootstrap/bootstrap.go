// Package bootstrap wires the whole application: config, logging,
// database, engine, connection manager, state machine, event
// processor, services, scheduler, plugins and the HTTP/WebSocket
// server.
//
// Event conversion: the adapter speaks whatsapp.Event while the
// processor speaks events.Event (see the deviation note in
// internal/platform/events/processor.go — the two types carry exactly
// the contract's fields). convertEvent / convertToWhatsApp translate
// between them; both directions are mechanical field copies.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"auric/internal/config"
	"auric/internal/domain/contact"
	"auric/internal/domain/session"
	"auric/internal/infrastructure/database"
	"auric/internal/infrastructure/whatsapp"
	"auric/internal/platform/events"
	"auric/internal/platform/observability"
	"auric/internal/platform/plugins"
	"auric/internal/platform/scheduler"
	"auric/internal/services/contacts"
	"auric/internal/services/groups"
	"auric/internal/services/media"
	"auric/internal/services/messaging"
	"auric/internal/services/notifications"
	"auric/internal/services/synchronization"
	transporthttp "auric/internal/transport/http"
	"auric/internal/transport/websocket"
)

// Event queue sizes for the processor (Phase 1 defaults).
const (
	eventQueueSize     = 1024
	perChatQueueSize   = 32
	sessionHealthEvery = 5 * time.Minute
)

// NewWhatsAppEngine builds the WhatsApp engine (the protocol
// adapter) from config. This is the single place that knows the
// adapter constructor; cmd/server and cmd/cli both call it.
func NewWhatsAppEngine(ctx context.Context, cfg config.Config, log *slog.Logger) (whatsapp.Engine, error) {
	engine, err := whatsapp.NewWhatsmeowEngine(ctx, cfg, log)
	if err != nil {
		return nil, err
	}
	return engine, nil
}

// App is the wired application.
type App struct {
	cfg    config.Config
	log    *slog.Logger
	engine whatsapp.Engine

	metrics *observability.Metrics

	mu           sync.Mutex
	started      bool
	appCtx       context.Context
	cancel       context.CancelFunc
	store        *database.Store
	sm           *session.StateMachine
	manager      *whatsapp.ConnectionManager
	processor    *events.Processor
	messaging    *messaging.Service
	contacts     *contacts.Service
	groups       *groups.Service
	media        *media.Service
	syncSvc      *synchronization.Service
	notifSvc     *notifications.Service
	registry     *plugins.Registry
	sched        *scheduler.Scheduler
	server       *transporthttp.Server
	disconnected atomic.Bool // set on a disconnect event, read on the next Connected
}

// New validates the config and returns an unwired App. Nothing is
// opened yet: Start does the opening, so a bad config fails here and
// a bad database fails in Start. engine may be nil, in which case
// the server runs without WhatsApp (status endpoints still serve;
// pairing and messaging are unavailable) and Start logs a warning.
func New(cfg config.Config, log *slog.Logger, engine whatsapp.Engine) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("bootstrap: invalid config: %w", err)
	}
	if log == nil {
		log = slog.Default()
	}
	return &App{
		cfg:     cfg,
		log:     log,
		engine:  engine,
		metrics: observability.New(),
	}, nil
}

// State returns the current session state, or "" before Start.
func (a *App) State() session.State {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sm == nil {
		return ""
	}
	return a.sm.State()
}

// Metrics returns the application's counters.
func (a *App) Metrics() *observability.Metrics { return a.metrics }

// Addr returns the address the HTTP server is listening on, or "" before
// Start.
func (a *App) Addr() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.server == nil {
		return ""
	}
	return a.server.Addr()
}

// Start opens the database, runs migrations, builds the state machine,
// connection manager, processor, services and HTTP server, registers
// the engine handler, and starts everything. It returns promptly once
// the server is listening; the engine connects through the manager
// (synchronously for the first attempt, then via its reconnect loop).
// On failure it cleans up anything it already opened and returns the
// error.
func (a *App) Start(ctx context.Context) error {
	a.mu.Lock()
	if a.started {
		a.mu.Unlock()
		return fmt.Errorf("bootstrap: app already started")
	}
	a.mu.Unlock()

	appCtx, cancel := context.WithCancel(ctx)
	a.mu.Lock()
	a.appCtx = appCtx
	a.cancel = cancel
	a.mu.Unlock()

	cleanup := func() {
		cancel()
		a.mu.Lock()
		store := a.store
		processor := a.processor
		a.store = nil
		a.mu.Unlock()
		if processor != nil {
			processor.Stop()
		}
		if store != nil {
			_ = store.Close()
		}
		// The manager is never connected yet on this path (Connect
		// runs last in Start), so closing the engine directly is
		// safe; Close is idempotent.
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}

	// Database: open + migrate.
	store, err := database.Open(appCtx, a.cfg.DBPath)
	if err != nil {
		cleanup()
		return fmt.Errorf("bootstrap: open database: %w", err)
	}
	if err := store.Migrate(appCtx); err != nil {
		_ = store.Close()
		cleanup()
		return fmt.Errorf("bootstrap: migrate database: %w", err)
	}

	a.mu.Lock()
	a.store = store
	a.sm = session.New()
	a.contacts = contacts.New(store, a.log)
	a.groups = groups.New(store, a.log)
	a.media = media.New(store, a.log)
	a.syncSvc = synchronization.New(a.log)
	a.notifSvc = notifications.New(a.log)
	a.registry = plugins.New(a.log)
	a.sched = scheduler.New(a.log)
	a.mu.Unlock()

	// Messaging service: the processor handler. Its HandleEvent takes
	// whatsapp.Event, so the handler adapts the processor's
	// events.Event back; both types carry the same fields.
	a.messaging = messaging.New(a.engine, store, a.log)
	handler := func(ctx context.Context, ev events.Event) error {
		return a.messaging.HandleEvent(ctx, convertToWhatsApp(ev))
	}
	a.processor = events.New(eventQueueSize, perChatQueueSize, handler, a.log)
	a.processor.Start(appCtx)

	// HTTP + WebSocket server, with the Phase 2 chat API wired in:
	// messaging.Service is the MessageSender, and the store adapter
	// below is the StoreReader (it converts database.Chat to the
	// API's Chat shape so the http package never imports database).
	a.server = transporthttp.New(a.cfg, store, a.engine, a.sm, a.metrics, a.log,
		transporthttp.WithAPI(a.messaging, &storeReaderAdapter{store: store}))

	// Engine events: persist (via the processor, which is the ACK
	// path), update metrics, and broadcast to WebSocket clients. The
	// bool returned is the persistence ACK: true only when the event
	// was durably handled. State transitions and reconnects belong to
	// the connection manager, not to this handler.
	if a.engine != nil {
		a.engine.AddHandler(a.handleEngineEvent)
		// The manager registers its own lifecycle handler and owns
		// state transitions, QR forwarding and reconnects.
		a.manager = whatsapp.NewConnectionManager(a.engine, a.sm, nil, a.log, nil)
	}

	// Scheduler: one Phase 1 job, a 5-minute session-health log.
	if err := a.sched.Add("session-health", sessionHealthEvery, a.sessionHealth); err != nil {
		cleanup()
		return fmt.Errorf("bootstrap: schedule session-health job: %w", err)
	}
	a.sched.Start(appCtx)

	// Plugins: none ship in Phase 1; Start is a no-op on an empty
	// registry, but the lifecycle is wired.
	if err := a.registry.Start(appCtx); err != nil {
		cleanup()
		return fmt.Errorf("bootstrap: start plugins: %w", err)
	}
	if err := a.syncSvc.Start(appCtx); err != nil {
		cleanup()
		return fmt.Errorf("bootstrap: start synchronization service: %w", err)
	}
	if err := a.notifSvc.Start(appCtx); err != nil {
		cleanup()
		return fmt.Errorf("bootstrap: start notifications service: %w", err)
	}

	if err := a.server.Start(appCtx); err != nil {
		cleanup()
		return fmt.Errorf("bootstrap: start http server: %w", err)
	}

	// Engine connect, through the manager: it handles QR (when not
	// logged in), the AwaitingPairing/Connected transitions and the
	// reconnect loop. A failed first attempt is logged, not fatal:
	// the server still serves status/health while offline.
	if a.manager != nil {
		if err := a.manager.Connect(appCtx); err != nil {
			a.log.Error("whatsapp connect failed", "error", err)
		}
	} else {
		a.log.Warn("no whatsapp engine wired: server runs without WhatsApp; pairing and messaging are unavailable")
	}

	a.mu.Lock()
	a.started = true
	a.mu.Unlock()
	return nil
}

// storeReaderAdapter adapts *database.Store to the http package's
// StoreReader interface. It lives here (not in http) precisely so
// http never imports the database package; the conversion from
// database.Chat to transporthttp.Chat is a mechanical field copy.
type storeReaderAdapter struct {
	store *database.Store
}

func (a *storeReaderAdapter) ListChats(ctx context.Context, limit, offset int) ([]transporthttp.Chat, error) {
	chats, err := a.store.ListChats(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	out := make([]transporthttp.Chat, 0, len(chats))
	for _, ch := range chats {
		out = append(out, transporthttp.Chat{
			ID:            ch.ID,
			JID:           ch.JID,
			Type:          ch.Type,
			Name:          ch.Name,
			LastMessageID: ch.LastMessageID,
			UnreadCount:   ch.UnreadCount,
			CreatedAt:     ch.CreatedAt,
			UpdatedAt:     ch.UpdatedAt,
		})
	}
	return out, nil
}

func (a *storeReaderAdapter) ListContacts(ctx context.Context, limit, offset int) ([]contact.Contact, error) {
	return a.store.ListContacts(ctx, limit, offset)
}

// convertEvent translates a whatsapp.Event to the processor's
// events.Event. Both types carry exactly the contract's fields.
func convertEvent(ev whatsapp.Event) events.Event {
	return events.Event{
		Kind:    events.Kind(ev.Kind),
		Message: ev.Message,
		Receipt: ev.Receipt,
		ChatID:  ev.ChatID,
		QRCode:  ev.QRCode,
		Reason:  ev.Reason,
		At:      ev.At,
	}
}

// convertToWhatsApp translates a processor events.Event back to a
// whatsapp.Event for the messaging service. It is the inverse of
// convertEvent.
func convertToWhatsApp(ev events.Event) whatsapp.Event {
	return whatsapp.Event{
		Kind:    whatsapp.EventKind(ev.Kind),
		Message: ev.Message,
		Receipt: ev.Receipt,
		ChatID:  ev.ChatID,
		QRCode:  ev.QRCode,
		Reason:  ev.Reason,
		At:      ev.At,
	}
}

// handleEngineEvent is registered with the engine. It persists the
// event through the processor (the ACK path), updates metrics, and
// broadcasts to WebSocket clients. It returns true only when the
// event was durably handled, so the adapter ACKs a message only after
// it is stored.
func (a *App) handleEngineEvent(ctx context.Context, ev whatsapp.Event) bool {
	converted := convertEvent(ev)
	err := a.processor.ProcessSync(ctx, converted)
	if err != nil {
		a.metrics.IncEventsFailed()
		a.log.Error("event handling failed", "kind", ev.Kind, "chat_id", ev.ChatID, "error", err)
	} else {
		a.metrics.IncEventsProcessed()
		if ev.Kind == whatsapp.EventMessage {
			a.metrics.IncMessagesReceived()
		}
	}

	// Reconnect accounting: a Connected that follows a disconnect is
	// a reconnection. The connection manager owns the states; this
	// only counts the transition for metrics.
	switch ev.Kind {
	case whatsapp.EventDisconnected:
		a.disconnected.Store(true)
	case whatsapp.EventConnected:
		if a.disconnected.Swap(false) {
			a.metrics.IncReconnects()
		}
	}

	// Broadcast to WebSocket clients. Data is a small JSON-safe map;
	// the QR string is included for QR events so a future pairing UI
	// can render it.
	data := map[string]any{"kind": string(ev.Kind)}
	if ev.ChatID != "" {
		data["chat_id"] = ev.ChatID
	}
	if ev.Reason != "" {
		data["reason"] = ev.Reason
	}
	if ev.QRCode != "" {
		data["qr"] = ev.QRCode
	}
	if ev.Message != nil {
		data["message_id"] = ev.Message.ProtocolID
	}
	a.server.Hub().Broadcast(websocket.Event{Type: string(ev.Kind), Data: data, At: ev.At})
	return err == nil
}

// sessionHealth is the 5-minute scheduler job: one log line with the
// session state and engine connectivity.
func (a *App) sessionHealth(ctx context.Context) {
	state := "unknown"
	if a.sm != nil {
		state = string(a.sm.State())
	}
	connected, loggedIn := false, false
	if a.engine != nil {
		connected = a.engine.IsConnected()
		loggedIn = a.engine.IsLoggedIn()
	}
	a.log.Info("session health",
		"state", state,
		"connected", connected,
		"logged_in", loggedIn,
		"ws_clients", a.server.Hub().Clients(),
	)
}

// Shutdown stops the application in the right order: cancel the run
// context, stop the HTTP server (and its WebSocket hub), stop the
// scheduler, plugins and stub services, drain the event processor,
// shut down the connection manager (state to ShuttingDown, engine
// disconnect and close, state machine to Disconnected), then close
// the database. Errors from independent steps are joined.
func (a *App) Shutdown(ctx context.Context) error {
	a.mu.Lock()
	if !a.started {
		a.mu.Unlock()
		return nil
	}
	a.started = false
	cancel := a.cancel
	manager := a.manager
	engine := a.engine
	sm := a.sm
	a.mu.Unlock()

	var errs []error

	// 1. Cancel the run context: background work (scheduler jobs,
	// engine connect) sees the shutdown.
	if cancel != nil {
		cancel()
	}

	// 2. HTTP server (and WebSocket hub) stop first: no new requests
	// or events arrive while the rest shuts down.
	if a.server != nil {
		if err := a.server.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}

	// 3. Scheduler, plugins and stub services.
	if a.sched != nil {
		a.sched.Stop()
	}
	if a.registry != nil {
		if err := a.registry.Stop(); err != nil {
			errs = append(errs, err)
		}
	}
	if a.syncSvc != nil {
		if err := a.syncSvc.Stop(); err != nil {
			errs = append(errs, err)
		}
	}
	if a.notifSvc != nil {
		if err := a.notifSvc.Stop(); err != nil {
			errs = append(errs, err)
		}
	}

	// 4. Event processor: stops accepting, drains queued events.
	if a.processor != nil {
		a.processor.Stop()
	}

	// 5. Connection manager (or, without one, the engine and state
	// machine directly): engine disconnect + close, state machine to
	// Disconnected. The manager is idempotent; with no engine there
	// is no manager and the state machine is driven here.
	if manager != nil {
		if err := manager.Shutdown(); err != nil {
			errs = append(errs, fmt.Errorf("bootstrap: connection manager shutdown: %w", err))
		}
	} else {
		if sm != nil {
			if err := sm.Transition(session.StateShuttingDown); err != nil {
				a.log.Warn("state transition failed", "to", session.StateShuttingDown, "error", err)
			}
		}
		if engine != nil {
			if err := engine.Disconnect(); err != nil {
				errs = append(errs, fmt.Errorf("bootstrap: engine disconnect: %w", err))
			}
			if err := engine.Close(); err != nil {
				errs = append(errs, fmt.Errorf("bootstrap: engine close: %w", err))
			}
		}
		if sm != nil {
			if err := sm.FinishShutdown(); err != nil {
				a.log.Warn("FinishShutdown failed", "error", err)
			}
		}
	}

	// 6. Database.
	if a.store != nil {
		if err := a.store.Close(); err != nil {
			errs = append(errs, fmt.Errorf("bootstrap: close database: %w", err))
		}
	}

	return errors.Join(errs...)
}
