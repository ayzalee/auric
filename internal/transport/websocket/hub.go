// Package websocket is the server's WebSocket layer: a Hub that fans
// typed events out to connected clients as JSON, and the GET /ws upgrade
// endpoint. It uses github.com/coder/websocket (already a transitive
// dependency of the protocol library; no new dependency is introduced).
//
// Backpressure rule: every client has a bounded send buffer of 256
// messages. Broadcast never blocks on a client: if a client's buffer
// is full, the client is disconnected and the disconnect is logged.
// A slow consumer therefore cannot stall the hub or other clients.
package websocket

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	wslib "github.com/coder/websocket"

	"auric/internal/platform/security"
)

// sendBufferSize bounds each client's outbound queue. 256 matches the
// contract and is large enough to absorb a burst of events while a
// client is briefly slow.
const sendBufferSize = 256

// writeTimeout bounds a single frame write to a client.
const writeTimeout = 10 * time.Second

// Event is one typed event broadcast to WebSocket clients. Data is
// marshalled to JSON as-is; keep it to JSON-safe values.
type Event struct {
	// Type is the event kind, e.g. "message", "connected", "qr".
	Type string `json:"type"`
	// Data is the event payload, if any.
	Data any `json:"data,omitempty"`
	// At is set by Broadcast when zero.
	At time.Time `json:"at"`
}

// Hub fans events out to registered clients.
type Hub struct {
	log *slog.Logger

	mu      sync.Mutex
	clients map[*Client]struct{}
}

// New returns an empty Hub.
func New(log *slog.Logger) *Hub {
	if log == nil {
		log = slog.Default()
	}
	return &Hub{log: log, clients: make(map[*Client]struct{})}
}

// Client is one connected WebSocket client.
type Client struct {
	hub  *Hub
	conn *wslib.Conn
	log  *slog.Logger

	// send is the bounded outbound queue. Broadcast writes to it
	// without blocking; the write pump drains it to the socket.
	send chan []byte

	done      chan struct{}
	closeOnce sync.Once
	sendClose sync.Once
}

// Register adds a client to the hub.
func (h *Hub) Register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c] = struct{}{}
	h.log.Info("websocket client connected", "clients", len(h.clients))
}

// Unregister removes a client from the hub and releases its resources.
// It is safe to call more than once.
func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
	}
	h.mu.Unlock()
	c.sendClose.Do(func() { close(c.send) })
	c.closeConn()
	h.log.Info("websocket client disconnected", "clients", len(h.clients))
}

// Clients returns the number of currently connected clients.
func (h *Hub) Clients() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// Broadcast marshals ev once and delivers it to every client. A client
// whose send buffer is full is disconnected (and the disconnect is
// logged) instead of blocking the hub or the other clients.
func (h *Hub) Broadcast(ev Event) {
	if ev.At.IsZero() {
		ev.At = time.Now().UTC()
	}
	data, err := json.Marshal(ev)
	if err != nil {
		h.log.Error("websocket broadcast marshal failed", "type", ev.Type, "error", err)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c.send <- data:
		default:
			// Slow client: drop it rather than block the hub.
			delete(h.clients, c)
			c.sendClose.Do(func() { close(c.send) })
			c.closeConn()
			h.log.Warn("websocket slow client disconnected (send buffer full)",
				"type", ev.Type, "clients", len(h.clients))
		}
	}
}

// Close disconnects every client. It is called during server shutdown.
func (h *Hub) Close() {
	h.mu.Lock()
	clients := make([]*Client, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
		delete(h.clients, c)
	}
	h.mu.Unlock()
	for _, c := range clients {
		c.sendClose.Do(func() { close(c.send) })
		c.closeConn()
	}
}

// ServeWS upgrades a GET /ws request to a WebSocket connection and
// serves it until the client disconnects. When authToken is non-empty,
// the request must carry "Authorization: Bearer <token>"; otherwise it
// gets 401 and no upgrade happens. Only GET is accepted.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request, authToken string) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if authToken != "" && !security.ValidateToken(authToken, security.BearerToken(r)) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}` + "\n"))
		return
	}
	conn, err := wslib.Accept(w, r, nil)
	if err != nil {
		h.log.Error("websocket accept failed", "error", err)
		return
	}
	c := &Client{
		hub:  h,
		conn: conn,
		log:  h.log,
		send: make(chan []byte, sendBufferSize),
		done: make(chan struct{}),
	}
	h.Register(c)
	go c.writePump(r.Context())
	c.readPump(r.Context())
	h.Unregister(c)
}

func (c *Client) closeConn() {
	c.closeOnce.Do(func() {
		close(c.done)
		// The closing handshake writes a close frame and then waits
		// for the peer's close echo, which a dead or slow peer may
		// never send. Run it in the background so a disconnect can
		// never block the hub (Broadcast) or shutdown: the close
		// frame itself is written promptly, which is what the peer
		// observes.
		go func() { _ = c.conn.Close(wslib.StatusNormalClosure, "") }()
	})
}

// readPump reads frames from the client until it disconnects or errors.
// Clients are not expected to send anything in Phase 1; frames are
// read and discarded so the connection stays healthy and a close is
// noticed promptly. It runs on the ServeWS goroutine.
func (c *Client) readPump(ctx context.Context) {
	for {
		_, _, err := c.conn.Read(ctx)
		if err != nil {
			return
		}
	}
}

// writePump drains the send queue to the socket. It exits when the
// send channel is closed (Unregister) or the request context ends.
func (c *Client) writePump(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.done:
			return
		case msg, ok := <-c.send:
			if !ok {
				return
			}
			wctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.conn.Write(wctx, wslib.MessageText, msg)
			cancel()
			if err != nil {
				return
			}
		}
	}
}
