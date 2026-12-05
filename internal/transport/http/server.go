// Package http is the HTTP transport: a net/http ServeMux server with
// health, readiness, status, metrics and WebSocket endpoints. It is
// the only frontend in Phase 1: GET / is a tiny status page, clearly
// labelled as such, not a chat UI.
//
// Dependencies are narrow interfaces (Store, Engine, StateMachine) so
// the server can be tested with fakes and so it never imports the
// protocol adapter (or any protocol type) itself.
package http

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"net"
	stdhttp "net/http"
	"sync"
	"time"

	"auric/internal/config"
	"auric/internal/domain/session"
	"auric/internal/platform/observability"
	"auric/internal/transport/middleware"
	"auric/internal/transport/websocket"
)

// Store is the database surface the server needs: a liveness probe.
// *database.Store implements it.
type Store interface {
	Ping(ctx context.Context) error
}

// Engine is the engine surface the server needs: connection state
// only. whatsapp.Engine implements it.
type Engine interface {
	IsConnected() bool
	IsLoggedIn() bool
}

// StateMachine is the session state surface the server needs.
// *session.StateMachine implements it.
type StateMachine interface {
	State() session.State
}

// Server is the HTTP server. It serves:
//
//	GET /healthz        200 {"status":"ok"} (no auth, no dependencies)
//	GET /readyz         200 only when the DB answers a ping and the
//	                     engine state is known; 503 otherwise
//	GET /api/v1/status  connection state, logged-in, uptime (auth when configured)
//	GET /metrics        plain-text counters, one "name value" line each
//	GET /ws             WebSocket upgrade (auth when configured)
//	GET /               tiny Phase 1 status page (not a chat UI)
type Server struct {
	cfg     config.Config
	store   Store
	engine  Engine
	sm      StateMachine
	metrics *observability.Metrics
	hub     *websocket.Hub
	log     *slog.Logger

	// sender / reader wire the Phase 2 chat API (see api.go). They
	// are nil when no option / SetAPI call supplies them; the API
	// handlers then answer 503 instead of the server failing to build.
	sender MessageSender
	reader StoreReader

	startedAt time.Time
	mux       *stdhttp.ServeMux
	srv       *stdhttp.Server

	mu       sync.Mutex
	listener net.Listener
	// lastEngine holds the last successfully observed engine state.
	// engineState falls back to it when the engine does not answer
	// promptly (see engineState).
	lastEngine engineSnapshot
}

type engineSnapshot struct {
	connected bool
	loggedIn  bool
}

// New builds a Server. It does not listen: call Start. A nil store,
// engine or state machine is tolerated (status reports unknown /
// disconnected, readyz reports not-ready) so the server stays usable
// in tests and in degraded boots; bootstrap always passes real ones.
// opts are applied before routes are registered; pass WithAPI to wire
// the Phase 2 chat API. Existing callers passing no options are
// unaffected.
func New(cfg config.Config, store Store, engine Engine, sm StateMachine, metrics *observability.Metrics, log *slog.Logger, opts ...Option) *Server {
	if metrics == nil {
		metrics = observability.New()
	}
	if log == nil {
		log = slog.Default()
	}
	s := &Server{
		cfg:       cfg,
		store:     store,
		engine:    engine,
		sm:        sm,
		metrics:   metrics,
		hub:       websocket.New(log),
		log:       log,
		startedAt: time.Now().UTC(),
		mux:       stdhttp.NewServeMux(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	s.routes()
	return s
}

// Hub returns the WebSocket hub so bootstrap can broadcast events.
func (s *Server) Hub() *websocket.Hub { return s.hub }

// Metrics returns the server's metrics.
func (s *Server) Metrics() *observability.Metrics { return s.metrics }

// Handler returns the mux with middleware applied, for embedding and
// for tests.
func (s *Server) Handler() stdhttp.Handler { return s.mux }

func (s *Server) routes() {
	// Global middleware: logging + recovery on every route.
	global := func(h stdhttp.Handler) stdhttp.Handler {
		return middleware.Chain(h, middleware.Logging(s.log), middleware.Recovery(s.log))
	}
	// API routes additionally get a 1MB body limit and bearer auth
	// when AURIC_AUTH_TOKEN is configured.
	api := func(h stdhttp.Handler) stdhttp.Handler {
		return middleware.Chain(h,
			middleware.Logging(s.log),
			middleware.Recovery(s.log),
			middleware.MaxBytes(middleware.DefaultMaxBytes),
			middleware.Auth(s.cfg.AuthToken),
		)
	}

	s.mux.Handle("GET /healthz", global(stdhttp.HandlerFunc(s.handleHealthz)))
	s.mux.Handle("GET /readyz", global(stdhttp.HandlerFunc(s.handleReadyz)))
	s.mux.Handle("GET /api/v1/status", api(stdhttp.HandlerFunc(s.handleStatus)))
	// Phase 2 chat API (handlers in api.go; 503 until WithAPI/SetAPI wires them).
	s.mux.Handle("POST /api/v1/messages", api(stdhttp.HandlerFunc(s.handleSendMessage)))
	s.mux.Handle("GET /api/v1/chats", api(stdhttp.HandlerFunc(s.handleListChats)))
	s.mux.Handle("GET /api/v1/chats/{id}/messages", api(stdhttp.HandlerFunc(s.handleListChatMessages)))
	s.mux.Handle("POST /api/v1/chats/{id}/read", api(stdhttp.HandlerFunc(s.handleMarkRead)))
	s.mux.Handle("GET /api/v1/contacts", api(stdhttp.HandlerFunc(s.handleListContacts)))
	s.mux.Handle("GET /metrics", global(s.metrics))
	s.mux.Handle("GET /ws", global(stdhttp.HandlerFunc(s.handleWS)))
	s.mux.Handle("GET /{$}", global(stdhttp.HandlerFunc(s.handleIndex)))
}

// Start listens on cfg.HTTPAddr and serves in the background. It
// returns an error synchronously when the address cannot be bound, so
// startup failures are fail-fast instead of silent. Use Shutdown to
// stop it.
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return fmt.Errorf("http: server already started")
	}
	ln, err := net.Listen("tcp", s.cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("http: listen %s: %w", s.cfg.HTTPAddr, err)
	}
	s.listener = ln
	s.srv = &stdhttp.Server{Handler: s.mux}
	go func() {
		if err := s.srv.Serve(ln); err != nil && err != stdhttp.ErrServerClosed {
			s.log.Error("http server serve failed", "error", err)
		}
	}()
	s.log.Info("http server listening", "addr", ln.Addr().String())
	return nil
}

// Shutdown stops accepting new connections, closes the WebSocket hub
// (disconnecting clients), and waits for in-flight requests to finish
// until ctx expires.
func (s *Server) Shutdown(ctx context.Context) error {
	s.hub.Close()
	s.mu.Lock()
	srv := s.srv
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	if err := srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("http: shutdown: %w", err)
	}
	return nil
}

// Addr returns the address the server is listening on, or "" before
// Start.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

func writeJSON(w stdhttp.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// state returns the known session state, or "unknown" when there is no
// state machine or it reports an empty state.
func (s *Server) state() session.State {
	if s.sm == nil {
		return ""
	}
	return s.sm.State()
}

// engineStateTimeout bounds how long a status request waits on the
// engine. The adapter can hold its internal lock for the whole of a
// Connect handshake (seconds, on a slow network), and a status page
// must not stall behind it.
const engineStateTimeout = time.Second

// engineState reports the engine's connected/logged-in flags. It
// queries the engine with a timeout and falls back to the last
// observed values, so a status request never blocks on a Connect that
// is still in flight.
func (s *Server) engineState() (connected, loggedIn bool) {
	if s.engine == nil {
		return false, false
	}
	type result struct {
		connected, loggedIn bool
	}
	ch := make(chan result, 1)
	go func() {
		ch <- result{s.engine.IsConnected(), s.engine.IsLoggedIn()}
	}()
	select {
	case r := <-ch:
		s.mu.Lock()
		s.lastEngine = engineSnapshot{connected: r.connected, loggedIn: r.loggedIn}
		s.mu.Unlock()
		return r.connected, r.loggedIn
	case <-time.After(engineStateTimeout):
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.lastEngine.connected, s.lastEngine.loggedIn
	}
}

func (s *Server) handleHealthz(w stdhttp.ResponseWriter, r *stdhttp.Request) {
	writeJSON(w, stdhttp.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReadyz(w stdhttp.ResponseWriter, r *stdhttp.Request) {
	// Ready means: the database answers a ping AND the engine state is
	// known (a state machine exists and reports a non-empty state).
	// Anything else is 503 so orchestrators do not route traffic here.
	if s.store == nil {
		writeJSON(w, stdhttp.StatusServiceUnavailable,
			map[string]string{"status": "not_ready", "reason": "database not configured"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, stdhttp.StatusServiceUnavailable,
			map[string]string{"status": "not_ready", "reason": "database ping failed"})
		return
	}
	if s.state() == "" {
		writeJSON(w, stdhttp.StatusServiceUnavailable,
			map[string]string{"status": "not_ready", "reason": "engine state unknown"})
		return
	}
	writeJSON(w, stdhttp.StatusOK, map[string]string{"status": "ready"})
}

type statusResponse struct {
	State         string `json:"state"`
	Connected     bool   `json:"connected"`
	LoggedIn      bool   `json:"logged_in"`
	UptimeSeconds int64  `json:"uptime_seconds"`
	StartedAt     string `json:"started_at"`
	WSClients     int    `json:"ws_clients"`
}

func (s *Server) handleStatus(w stdhttp.ResponseWriter, r *stdhttp.Request) {
	state := s.state()
	if state == "" {
		state = "unknown"
	}
	connected, loggedIn := s.engineState()
	writeJSON(w, stdhttp.StatusOK, statusResponse{
		State:         string(state),
		Connected:     connected,
		LoggedIn:      loggedIn,
		UptimeSeconds: int64(time.Since(s.startedAt) / time.Second),
		StartedAt:     s.startedAt.Format(time.RFC3339),
		WSClients:     s.hub.Clients(),
	})
}

func (s *Server) handleWS(w stdhttp.ResponseWriter, r *stdhttp.Request) {
	s.hub.ServeWS(w, r, s.cfg.AuthToken)
}

func (s *Server) handleIndex(w stdhttp.ResponseWriter, r *stdhttp.Request) {
	state := s.state()
	if state == "" {
		state = "unknown"
	}
	connected, loggedIn := s.engineState()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>Auric — Phase 1 status</title></head>
<body>
<h1>Auric — Phase 1 status page</h1>
<p><strong>This is a Phase 1 status page, not a chat UI.</strong> The chat
frontend arrives in Phase 2; this page only reports whether the server
is up and what the WhatsApp session is doing.</p>
<ul>
<li>State: %s</li>
<li>Connected: %t</li>
<li>Logged in: %t</li>
<li>Uptime: %s</li>
<li>WebSocket clients: %d</li>
</ul>
<p><a href="/healthz">/healthz</a> &middot; <a href="/readyz">/readyz</a> &middot;
<a href="/api/v1/status">/api/v1/status</a> &middot; <a href="/metrics">/metrics</a> &middot;
WebSocket: <code>/ws</code></p>
<p>Phase 2 chat API (Bearer auth when configured; see README for
examples): <code>POST /api/v1/messages</code> &middot;
<code>GET /api/v1/chats</code> &middot;
<code>GET /api/v1/chats/{id}/messages</code> &middot;
<code>POST /api/v1/chats/{id}/read</code> &middot;
<code>GET /api/v1/contacts</code></p>
</body>
</html>
`,
		html.EscapeString(string(state)),
		connected,
		loggedIn,
		html.EscapeString(time.Since(s.startedAt).Round(time.Second).String()),
		s.hub.Clients(),
	)
}
