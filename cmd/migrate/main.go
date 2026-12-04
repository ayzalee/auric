// Command auric-migrate applies the app database migrations and exits.
// It is also what `make migrate` runs.
//
// Exit codes: 0 when migrations applied cleanly, 1 on failure.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"auric/internal/config"
	"auric/internal/infrastructure/database"
	"auric/internal/infrastructure/logging"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "auric-migrate: load config: %v\n", err)
		os.Exit(1)
	}
	log, err := logging.New(cfg.LogLevel)
	if err != nil {
		fmt.Fprintf(os.Stderr, "auric-migrate: logging: %v\n", err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store, err := database.Open(ctx, cfg.DBPath)
	if err != nil {
		log.Error("open app database failed", "error", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close() }()
	if err := store.Migrate(ctx); err != nil {
		log.Error("migrate app database failed", "error", err)
		os.Exit(1)
	}
	log.Info("migrations applied", "db", cfg.DBPath)
	fmt.Println("migrations applied successfully")
}
