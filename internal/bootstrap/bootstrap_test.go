package bootstrap

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"auric/internal/config"
	"auric/internal/domain/message"
	"auric/internal/domain/session"
	"auric/internal/infrastructure/whatsapp"
)

func testConfig(t *testing.T) config.Config {
	t.Helper()
	return config.Config{
		HTTPAddr:       "127.0.0.1:0",
		DataDir:        t.TempDir(),
		DBPath:         filepath.Join(t.TempDir(), "auric.db"),
		WhatsAppDBPath: filepath.Join(t.TempDir(), "wa-session.db"),
		LogLevel:       "info",
		AuthToken:      "",
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestStartShutdownWithoutEngine(t *testing.T) {
	app, err := New(testConfig(t), testLogger(), nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	// Without an engine the state machine stays Disconnected (a known
	// state), so the server reports it on /api/v1/status.
	if got := app.State(); got != session.StateDisconnected {
		t.Fatalf("state = %q, want disconnected", got)
	}
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := app.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if got := app.State(); got != session.StateDisconnected {
		t.Fatalf("state after shutdown = %q, want disconnected (terminal)", got)
	}
	// Second Shutdown is a no-op.
	if err := app.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("second Shutdown: %v", err)
	}
}

func TestStartFailsOnBadDBPath(t *testing.T) {
	cfg := testConfig(t)
	// Make the DB's parent a regular file, so no database can be
	// created under it.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	cfg.DBPath = filepath.Join(blocker, "auric.db")
	app, err := New(cfg, testLogger(), nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := app.Start(context.Background()); err == nil {
		t.Fatal("Start with an unusable DB path must fail")
		_ = app.Shutdown(context.Background())
	}
}

func TestConvertEvent(t *testing.T) {
	ev := convertEvent(whatsapp.Event{
		Kind:   whatsapp.EventMessage,
		ChatID: "123@s.whatsapp.net",
		Message: &message.Message{
			ProtocolID: "proto1",
			ChatID:     "123@s.whatsapp.net",
			Body:       "hello",
		},
		At: time.Now(),
	})
	if ev.Kind != "message" || ev.ChatID != "123@s.whatsapp.net" || ev.QRCode != "" {
		t.Fatalf("convertEvent = %+v", ev)
	}
	if ev.Message == nil || ev.Message.ProtocolID != "proto1" || ev.Message.Body != "hello" {
		t.Fatalf("convertEvent message = %+v", ev.Message)
	}
	qr := convertEvent(whatsapp.Event{Kind: whatsapp.EventQR, QRCode: "qr-string"})
	if qr.Kind != "qr" || qr.QRCode != "qr-string" {
		t.Fatalf("convertEvent QR = %+v", qr)
	}
}

func TestServerServesWhileRunning(t *testing.T) {
	app, err := New(testConfig(t), testLogger(), nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		_ = app.Shutdown(shutdownCtx)
	}()
	if app.Addr() == "" {
		t.Fatal("Addr must be set after Start")
	}
	resp, err := http.Get("http://" + app.Addr() + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("live /healthz status = %d, want 200", resp.StatusCode)
	}
	// Without an engine the app is not ready: the state machine is
	// known (Disconnected) and the DB pings, so readyz is 200 here.
	// (With a real engine the same endpoint reflects live state.)
	resp2, err := http.Get("http://" + app.Addr() + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("live /readyz status = %d, want 200", resp2.StatusCode)
	}
}
