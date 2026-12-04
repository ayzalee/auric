package http

import (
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
