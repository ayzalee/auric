// Command auric-server is the Auric server: it loads config, builds
// the WhatsApp engine, wires the application through bootstrap, serves
// HTTP + WebSocket, and shuts down gracefully on SIGINT/SIGTERM.
//
// Exit codes: 0 on a clean shutdown, 1 on a startup failure (logged).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"auric/internal/bootstrap"
	"auric/internal/config"
	"auric/internal/infrastructure/logging"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "auric-server: load config: %v\n", err)
		os.Exit(1)
	}
	log, err := logging.New(cfg.LogLevel)
	if err != nil {
		fmt.Fprintf(os.Stderr, "auric-server: logging: %v\n", err)
		os.Exit(1)
	}
	if !cfg.AuthEnabled() {
		log.Warn("auth disabled: AURIC_AUTH_TOKEN is not set; API and WebSocket endpoints accept unauthenticated requests")
	}

	// WhatsApp engine (Agent B's adapter). This opens the protocol
	// session store on cfg.WhatsAppDBPath; it does not connect yet.
	engineCtx, engineCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer engineCancel()
	engine, err := bootstrap.NewWhatsAppEngine(engineCtx, cfg, log)
	if err != nil {
		log.Error("build whatsapp engine failed", "error", err)
		os.Exit(1)
	}

	// Event handling is wired inside bootstrap: the messaging service
	// persists inbound events through the processor (the ACK path).
	app, err := bootstrap.New(cfg, log, engine)
	if err != nil {
		log.Error("wire application failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Start(ctx); err != nil {
		log.Error("start failed", "error", err)
		os.Exit(1)
	}
	log.Info("auric server started", "addr", cfg.HTTPAddr, "state", app.State())

	<-ctx.Done()
	log.Info("shutdown signal received")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := app.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown failed", "error", err)
		os.Exit(1)
	}
	log.Info("auric server stopped")
}
