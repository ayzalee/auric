package websocket

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	wslib "github.com/coder/websocket"
)

// dial opens a client connection to the test server's /ws endpoint.
func dial(t *testing.T, srv *httptest.Server, token string) *wslib.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	opts := &wslib.DialOptions{}
	if token != "" {
		opts.HTTPHeader = http.Header{"Authorization": []string{"Bearer " + token}}
	}
	// httptest gives an http:// URL; coder/websocket wants ws://.
	wsURL := "ws" + srv.URL[len("http"):] + "/ws"
	conn, _, err := wslib.Dial(ctx, wsURL, opts)
	if err != nil {
		t.Fatalf("dial %s: %v", wsURL, err)
	}
	return conn
}

// waitClients waits until the hub reports want clients (the upgrade
// handshake completes before ServeWS registers the client, so a dial
// that just returned does not guarantee registration yet).
func waitClients(t *testing.T, h *Hub, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for h.Clients() != want && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if h.Clients() != want {
		t.Fatalf("clients = %d, want %d", h.Clients(), want)
	}
}

func TestHubBroadcastDeliversJSON(t *testing.T) {
	h := New(slog.Default())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeWS(w, r, "")
	}))
	defer srv.Close()

	conn := dial(t, srv, "")
	defer conn.Close(wslib.StatusNormalClosure, "")
	waitClients(t, h, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	h.Broadcast(Event{Type: "connected", Data: map[string]any{"state": "connected"}})

	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var ev Event
	if err := json.Unmarshal(data, &ev); err != nil {
		t.Fatalf("unmarshal %q: %v", data, err)
	}
	if ev.Type != "connected" {
		t.Fatalf("type = %q, want connected", ev.Type)
	}
	if ev.At.IsZero() {
		t.Fatal("At must be set by Broadcast")
	}
}

func TestHubAuth(t *testing.T) {
	h := New(slog.Default())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeWS(w, r, "s3cret")
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsURL := "ws" + srv.URL[len("http"):] + "/ws"

	// No token: the upgrade must fail.
	if _, _, err := wslib.Dial(ctx, wsURL, nil); err == nil {
		t.Fatal("dial without token must fail")
	}
	// Wrong token: must fail.
	bad := &wslib.DialOptions{HTTPHeader: http.Header{"Authorization": []string{"Bearer nope"}}}
	if _, _, err := wslib.Dial(ctx, wsURL, bad); err == nil {
		t.Fatal("dial with wrong token must fail")
	}
	// Right token: must succeed.
	conn := dial(t, srv, "s3cret")
	defer conn.Close(wslib.StatusNormalClosure, "")
	waitClients(t, h, 1)
}

func TestHubSlowClientDisconnected(t *testing.T) {
	h := New(slog.Default())
	// Accept a raw connection on a test server so we own the server-side
	// *websocket.Conn, then build a Client manually WITHOUT starting its
	// write pump. Pre-filling its send buffer makes the slow path in
	// Broadcast deterministic: the next Broadcast must disconnect it
	// instead of blocking the hub.
	serverConnCh := make(chan *wslib.Conn, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := wslib.Accept(w, r, nil)
		if err != nil {
			return
		}
		serverConnCh <- conn
	}))
	defer srv.Close()
	clientConn := dial(t, srv, "")
	defer clientConn.Close(wslib.StatusNormalClosure, "")

	var serverConn *wslib.Conn
	select {
	case serverConn = <-serverConnCh:
	case <-time.After(5 * time.Second):
		t.Fatal("server did not accept the connection")
	}
	c := &Client{
		hub:  h,
		conn: serverConn,
		log:  h.log,
		send: make(chan []byte, sendBufferSize),
		done: make(chan struct{}),
	}
	h.Register(c)
	for i := 0; i < sendBufferSize; i++ {
		c.send <- []byte("pre-filled")
	}

	done := make(chan struct{})
	go func() {
		h.Broadcast(Event{Type: "message", Data: map[string]any{"n": 1}})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Broadcast blocked on a slow client")
	}
	if h.Clients() != 0 {
		t.Fatalf("clients = %d, want 0 after slow-client disconnect", h.Clients())
	}
	// The server side closed the connection, so the client side must
	// see the close.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, _, err := clientConn.Read(ctx); err == nil {
		t.Fatal("client connection must be closed after slow-client disconnect")
	}
}

func TestHubCloseDisconnectsAll(t *testing.T) {
	h := New(slog.Default())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeWS(w, r, "")
	}))
	defer srv.Close()
	c1 := dial(t, srv, "")
	defer c1.Close(wslib.StatusNormalClosure, "")
	c2 := dial(t, srv, "")
	defer c2.Close(wslib.StatusNormalClosure, "")
	waitClients(t, h, 2)
	h.Close()
	if h.Clients() != 0 {
		t.Fatalf("clients = %d, want 0 after Close", h.Clients())
	}
}
