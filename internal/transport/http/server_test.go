package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"auric/internal/config"
	"auric/internal/domain/contact"
	"auric/internal/domain/message"
	"auric/internal/domain/session"
	"auric/internal/platform/observability"
)

type fakeStore struct {
	pingErr error
}

func (f *fakeStore) Ping(context.Context) error { return f.pingErr }

type fakeEngine struct {
	connected bool
	loggedIn  bool
}

func (f *fakeEngine) IsConnected() bool { return f.connected }
func (f *fakeEngine) IsLoggedIn() bool  { return f.loggedIn }

func newTestServer(t *testing.T, store Store, engine Engine, sm StateMachine, token string) *Server {
	t.Helper()
	cfg := config.Config{HTTPAddr: "127.0.0.1:0", AuthToken: token}
	return New(cfg, store, engine, sm, observability.New(), slog.Default())
}

// --- Phase 2 chat API fakes ---

type fakeSender struct {
	sent        message.Message
	sendErr     error
	markReadErr error
	messages    []message.Message
	listErr     error
	markedChat  string
	markedIDs   []string
}

func (f *fakeSender) SendText(_ context.Context, to, body string) (message.Message, error) {
	if f.sendErr != nil {
		return message.Message{}, f.sendErr
	}
	f.sent = message.Message{
		ID:         to + ":abc123",
		ProtocolID: "abc123",
		ChatID:     to,
		IsFromMe:   true,
		Type:       message.TypeText,
		Body:       body,
		Timestamp:  time.Date(2026, 12, 5, 13, 0, 0, 0, time.UTC),
		CreatedAt:  time.Date(2026, 12, 5, 13, 0, 0, 0, time.UTC),
	}
	return f.sent, nil
}

func (f *fakeSender) MarkRead(_ context.Context, chatID string, ids []string) error {
	f.markedChat, f.markedIDs = chatID, ids
	return f.markReadErr
}

func (f *fakeSender) ListMessages(_ context.Context, chatID string, _, _ int) ([]message.Message, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.messages, nil
}

type fakeReader struct {
	chats    []Chat
	contacts []contact.Contact
	err      error
}

func (f *fakeReader) ListChats(_ context.Context, _, _ int) ([]Chat, error) {
	return f.chats, f.err
}

func (f *fakeReader) ListContacts(_ context.Context, _, _ int) ([]contact.Contact, error) {
	return f.contacts, f.err
}

func newTestAPIServer(t *testing.T, token string, sender MessageSender, reader StoreReader) *Server {
	t.Helper()
	cfg := config.Config{HTTPAddr: "127.0.0.1:0", AuthToken: token}
	return New(cfg, &fakeStore{}, &fakeEngine{}, session.New(), observability.New(), slog.Default(), WithAPI(sender, reader))
}

func do(t *testing.T, s *Server, method, path, body, token string) (int, string) {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, path, rdr)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	b, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(b)
}

func get(t *testing.T, s *Server, path string, token string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(body)
}

func TestHealthz(t *testing.T) {
	s := newTestServer(t, &fakeStore{}, &fakeEngine{}, session.New(), "")
	code, body := get(t, s, "/healthz", "")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	var v map[string]string
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("body %q is not JSON: %v", body, err)
	}
	if v["status"] != "ok" {
		t.Fatalf("status = %q, want ok", v["status"])
	}
}

func TestReadyz(t *testing.T) {
	sm := session.New() // starts Disconnected, a known state

	t.Run("ready when db pings and state known", func(t *testing.T) {
		s := newTestServer(t, &fakeStore{}, &fakeEngine{}, sm, "")
		code, body := get(t, s, "/readyz", "")
		if code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %s)", code, body)
		}
	})
	t.Run("503 when db ping fails", func(t *testing.T) {
		s := newTestServer(t, &fakeStore{pingErr: errors.New("down")}, &fakeEngine{}, sm, "")
		code, _ := get(t, s, "/readyz", "")
		if code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", code)
		}
	})
	t.Run("503 when state machine is nil", func(t *testing.T) {
		s := newTestServer(t, &fakeStore{}, &fakeEngine{}, nil, "")
		code, _ := get(t, s, "/readyz", "")
		if code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", code)
		}
	})
	t.Run("503 when store is nil", func(t *testing.T) {
		s := newTestServer(t, nil, &fakeEngine{}, sm, "")
		code, _ := get(t, s, "/readyz", "")
		if code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", code)
		}
	})
}

func TestStatusEndpoint(t *testing.T) {
	sm := session.New()
	for _, to := range []session.State{session.StateInitializing, session.StateConnecting, session.StateConnected} {
		if err := sm.Transition(to); err != nil {
			t.Fatalf("Transition to %q: %v", to, err)
		}
	}
	s := newTestServer(t, &fakeStore{}, &fakeEngine{connected: true, loggedIn: true}, sm, "")
	code, body := get(t, s, "/api/v1/status", "")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	var v statusResponse
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	if v.State != "connected" || !v.Connected || !v.LoggedIn {
		t.Fatalf("status = %+v", v)
	}
	if v.UptimeSeconds < 0 || v.StartedAt == "" {
		t.Fatalf("uptime/started_at missing: %+v", v)
	}
}

func TestStatusEndpointAuth(t *testing.T) {
	s := newTestServer(t, &fakeStore{}, &fakeEngine{}, session.New(), "s3cret")
	code, _ := get(t, s, "/api/v1/status", "")
	if code != http.StatusUnauthorized {
		t.Fatalf("no token: status = %d, want 401", code)
	}
	code, _ = get(t, s, "/api/v1/status", "s3cret")
	if code != http.StatusOK {
		t.Fatalf("with token: status = %d, want 200", code)
	}
	// Health stays public even when auth is configured.
	code, _ = get(t, s, "/healthz", "")
	if code != http.StatusOK {
		t.Fatalf("healthz: status = %d, want 200", code)
	}
}

func TestIndexPageIsLabelledStatusPage(t *testing.T) {
	s := newTestServer(t, &fakeStore{}, &fakeEngine{}, session.New(), "")
	code, body := get(t, s, "/", "")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if !strings.Contains(body, "Phase 1 status page") {
		t.Fatalf("index must be labelled a Phase 1 status page, got:\n%s", body)
	}
	if !strings.Contains(body, "not a chat UI") {
		t.Fatalf("index must say it is not a chat UI, got:\n%s", body)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	s := newTestServer(t, &fakeStore{}, &fakeEngine{}, session.New(), "")
	s.Metrics().IncMessagesReceived()
	code, body := get(t, s, "/metrics", "")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if !strings.Contains(body, "messages_received 1\n") {
		t.Fatalf("body = %q", body)
	}
}

func TestServerStartAndShutdown(t *testing.T) {
	s := newTestServer(t, &fakeStore{}, &fakeEngine{}, session.New(), "")
	ctx := context.Background()
	if err := s.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if s.Addr() == "" {
		t.Fatal("Addr must be set after Start")
	}
	resp, err := http.Get("http://" + s.Addr() + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("live /healthz status = %d, want 200", resp.StatusCode)
	}
	if err := s.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

// blockingEngine never answers IsConnected/IsLoggedIn: it simulates an
// adapter whose internal lock is held by a Connect handshake in
// progress.
type blockingEngine struct {
	entered chan struct{}
}

func (b *blockingEngine) IsConnected() bool {
	select {
	case <-b.entered:
	default:
		close(b.entered)
	}
	select {} // block forever
}

func (b *blockingEngine) IsLoggedIn() bool { return false }

func TestStatusDoesNotBlockOnStuckEngine(t *testing.T) {
	s := newTestServer(t, &fakeStore{}, &blockingEngine{entered: make(chan struct{})}, session.New(), "")
	start := time.Now()
	code, body := get(t, s, "/api/v1/status", "")
	elapsed := time.Since(start)
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	// Must return after the ~1s engine timeout, not hang on the engine.
	if elapsed > 5*time.Second {
		t.Fatalf("status took %v, want under ~5s", elapsed)
	}
	var v statusResponse
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	// No observation was ever made, so the fallback is disconnected.
	if v.Connected || v.LoggedIn {
		t.Fatalf("status = %+v, want disconnected fallback", v)
	}
}

func TestEngineStateCachesLastObservation(t *testing.T) {
	eng := &fakeEngine{connected: true, loggedIn: true}
	s := newTestServer(t, &fakeStore{}, eng, session.New(), "")
	connected, loggedIn := s.engineState()
	if !connected || !loggedIn {
		t.Fatalf("engineState = %v/%v, want true/true", connected, loggedIn)
	}
	// Flip the engine and observe the new values are picked up.
	eng.connected, eng.loggedIn = false, false
	connected, loggedIn = s.engineState()
	if connected || loggedIn {
		t.Fatalf("engineState = %v/%v, want false/false", connected, loggedIn)
	}
}

func TestSendMessageSuccess(t *testing.T) {
	sender := &fakeSender{}
	s := newTestAPIServer(t, "", sender, &fakeReader{})
	code, body := do(t, s, http.MethodPost, "/api/v1/messages", `{"to":"123@s.whatsapp.net","body":"hello"}`, "")
	if code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", code, body)
	}
	var v messageResponse
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	if v.ChatID != "123@s.whatsapp.net" || v.Body != "hello" || !v.IsFromMe || v.Type != "text" {
		t.Fatalf("message = %+v", v)
	}
	if v.ID != "123@s.whatsapp.net:abc123" || v.ProtocolID != "abc123" {
		t.Fatalf("ids = %q/%q", v.ID, v.ProtocolID)
	}
}

func TestSendMessageValidation(t *testing.T) {
	s := newTestAPIServer(t, "", &fakeSender{}, &fakeReader{})
	for _, tc := range []struct {
		name, body string
	}{
		{"empty body", `{"to":"123@s.whatsapp.net","body":""}`},
		{"whitespace body", `{"to":"123@s.whatsapp.net","body":"  "}`},
		{"bad JID", `{"to":"not-a-jid","body":"hello"}`},
		{"empty JID", `{"to":"","body":"hello"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, body := do(t, s, http.MethodPost, "/api/v1/messages", tc.body, "")
			if code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", code, body)
			}
			var v errorResponse
			if err := json.Unmarshal([]byte(body), &v); err != nil || v.Error == "" {
				t.Fatalf("body %q should be a JSON error: %v", body, err)
			}
		})
	}
}

func TestSendMessageEngineFailureIs502(t *testing.T) {
	s := newTestAPIServer(t, "", &fakeSender{sendErr: errors.New("engine down")}, &fakeReader{})
	code, body := do(t, s, http.MethodPost, "/api/v1/messages", `{"to":"123@s.whatsapp.net","body":"hello"}`, "")
	if code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502 (body %s)", code, body)
	}
}

func TestSendMessageUnavailableIs503(t *testing.T) {
	// No WithAPI: the server still builds (New signature unchanged)
	// but the chat API answers 503.
	s := newTestServer(t, &fakeStore{}, &fakeEngine{}, session.New(), "")
	code, _ := do(t, s, http.MethodPost, "/api/v1/messages", `{"to":"123@s.whatsapp.net","body":"hello"}`, "")
	if code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", code)
	}
}

func TestListChats(t *testing.T) {
	reader := &fakeReader{chats: []Chat{
		{ID: "123@s.whatsapp.net", JID: "123@s.whatsapp.net", Type: "dm", Name: "Alice", UnreadCount: 2},
		{ID: "456@g.us", JID: "456@g.us", Type: "group", Name: "Team"},
	}}
	s := newTestAPIServer(t, "", &fakeSender{}, reader)
	code, body := do(t, s, http.MethodGet, "/api/v1/chats", "", "")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", code, body)
	}
	var v struct {
		Chats  []Chat `json:"chats"`
		Limit  int    `json:"limit"`
		Offset int    `json:"offset"`
		Count  int    `json:"count"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	if v.Count != 2 || len(v.Chats) != 2 || v.Limit != 50 || v.Offset != 0 {
		t.Fatalf("list = %+v", v)
	}
	if v.Chats[0].Name != "Alice" || v.Chats[0].UnreadCount != 2 {
		t.Fatalf("chats = %+v", v.Chats)
	}
}

func TestListChatMessages(t *testing.T) {
	sender := &fakeSender{messages: []message.Message{
		{ID: "123@s.whatsapp.net:m1", ProtocolID: "m1", ChatID: "123@s.whatsapp.net", Body: "first", Type: message.TypeText},
		{ID: "123@s.whatsapp.net:m2", ProtocolID: "m2", ChatID: "123@s.whatsapp.net", Body: "second", Type: message.TypeText},
	}}
	s := newTestAPIServer(t, "", sender, &fakeReader{})
	code, body := do(t, s, http.MethodGet, "/api/v1/chats/123@s.whatsapp.net/messages", "", "")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", code, body)
	}
	var v struct {
		ChatID   string            `json:"chat_id"`
		Messages []messageResponse `json:"messages"`
		Count    int               `json:"count"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	if v.ChatID != "123@s.whatsapp.net" || v.Count != 2 || len(v.Messages) != 2 {
		t.Fatalf("list = %+v", v)
	}
	// Chronological: the fake returns oldest first and the API keeps that order.
	if v.Messages[0].Body != "first" || v.Messages[1].Body != "second" {
		t.Fatalf("order = %+v", v.Messages)
	}
}

func TestListContacts(t *testing.T) {
	reader := &fakeReader{contacts: []contact.Contact{
		{JID: "123@s.whatsapp.net", PushName: "Alice", FullName: "Alice A"},
	}}
	s := newTestAPIServer(t, "", &fakeSender{}, reader)
	code, body := do(t, s, http.MethodGet, "/api/v1/contacts", "", "")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", code, body)
	}
	var v struct {
		Contacts []contactResponse `json:"contacts"`
		Count    int               `json:"count"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	if v.Count != 1 || v.Contacts[0].PushName != "Alice" || v.Contacts[0].JID != "123@s.whatsapp.net" {
		t.Fatalf("list = %+v", v)
	}
}

func TestPaginationValidation(t *testing.T) {
	s := newTestAPIServer(t, "", &fakeSender{}, &fakeReader{})
	for _, path := range []string{
		"/api/v1/chats?limit=abc",
		"/api/v1/chats?limit=0",
		"/api/v1/chats?offset=-1",
		"/api/v1/contacts?offset=xyz",
	} {
		code, _ := do(t, s, http.MethodGet, path, "", "")
		if code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400", path, code)
		}
	}
	// limit above the cap is clamped to 200, not rejected.
	code, body := do(t, s, http.MethodGet, "/api/v1/chats?limit=999", "", "")
	if code != http.StatusOK {
		t.Fatalf("limit=999: status = %d, want 200 (body %s)", code, body)
	}
	var v struct {
		Limit int `json:"limit"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil || v.Limit != 200 {
		t.Fatalf("limit=999: body %q, want limit 200", body)
	}
}

func TestMarkRead(t *testing.T) {
	sender := &fakeSender{}
	s := newTestAPIServer(t, "", sender, &fakeReader{})
	code, body := do(t, s, http.MethodPost, "/api/v1/chats/123@s.whatsapp.net/read", `{"ids":["m1","m2"]}`, "")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", code, body)
	}
	if sender.markedChat != "123@s.whatsapp.net" || len(sender.markedIDs) != 2 {
		t.Fatalf("marked = %q %v", sender.markedChat, sender.markedIDs)
	}
}

func TestMarkReadEmptyIDsIs400(t *testing.T) {
	s := newTestAPIServer(t, "", &fakeSender{}, &fakeReader{})
	for _, body := range []string{`{"ids":[]}`, `{}`} {
		code, _ := do(t, s, http.MethodPost, "/api/v1/chats/123@s.whatsapp.net/read", body, "")
		if code != http.StatusBadRequest {
			t.Fatalf("body %s: status = %d, want 400", body, code)
		}
	}
}

func TestChatAPIAuthEnforced(t *testing.T) {
	s := newTestAPIServer(t, "s3cret", &fakeSender{}, &fakeReader{})
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/chats"},
		{http.MethodGet, "/api/v1/contacts"},
		{http.MethodPost, "/api/v1/messages"},
	} {
		code, _ := do(t, s, tc.method, tc.path, `{"to":"123@s.whatsapp.net","body":"hi"}`, "")
		if code != http.StatusUnauthorized {
			t.Fatalf("%s %s without token: status = %d, want 401", tc.method, tc.path, code)
		}
	}
	code, _ := do(t, s, http.MethodGet, "/api/v1/chats", "", "s3cret")
	if code != http.StatusOK {
		t.Fatalf("with token: status = %d, want 200", code)
	}
}
