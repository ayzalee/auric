// Command auric is the Auric CLI. It shares config and the database
// with the server (same AURIC_ environment, same files).
//
// Usage:
//
//	auric status    show config, database reachability and pairing file state
//	auric pair      pair a phone by printing a QR code string
//	auric logout    remove this device from the phone's linked devices
//	auric migrate   apply app database migrations and exit
//
// Exit codes: 0 on success, 1 on failure, 2 on a usage error.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"auric/internal/bootstrap"
	"auric/internal/config"
	"auric/internal/infrastructure/database"
	"auric/internal/infrastructure/logging"
	"auric/internal/infrastructure/whatsapp"
)

func main() {
	if len(os.Args) < 2 {
		usage(os.Stderr)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "status":
		err = cmdStatus()
	case "pair":
		err = cmdPair()
	case "logout":
		err = cmdLogout()
	case "migrate":
		err = cmdMigrate()
	case "-h", "--help", "help":
		usage(os.Stdout)
		return
	default:
		fmt.Fprintf(os.Stderr, "auric: unknown subcommand %q\n", os.Args[1])
		usage(os.Stderr)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "auric: %v\n", err)
		os.Exit(1)
	}
}

func usage(w *os.File) {
	fmt.Fprint(w, `Usage: auric <subcommand>

Subcommands:
  status    show config, database reachability and pairing file state
  pair      pair a phone by printing a QR code string
  logout    remove this device from the phone's linked devices
  migrate   apply app database migrations and exit
`)
}

// load returns the config and logger shared by every subcommand.
func load() (config.Config, *slog.Logger, error) {
	cfg, err := config.Load()
	if err != nil {
		return config.Config{}, nil, fmt.Errorf("load config: %w", err)
	}
	log, err := logging.New(cfg.LogLevel)
	if err != nil {
		return config.Config{}, nil, fmt.Errorf("logging: %w", err)
	}
	return cfg, log, nil
}

// cmdStatus prints config and database state. Live engine state is
// only available from the running server (GET /api/v1/status); the
// CLI is a separate process and cannot see the server's in-memory
// state machine.
func cmdStatus() error {
	cfg, _, err := load()
	if err != nil {
		return err
	}
	fmt.Printf("HTTP address:      %s\n", cfg.HTTPAddr)
	fmt.Printf("Data directory:    %s\n", cfg.DataDir)
	fmt.Printf("App database:      %s\n", cfg.DBPath)
	fmt.Printf("WhatsApp database: %s\n", cfg.WhatsAppDBPath)
	fmt.Printf("Log level:         %s\n", cfg.LogLevel)
	fmt.Printf("Auth:              %s\n", map[bool]string{true: "enabled (bearer token)", false: "disabled"}[cfg.AuthEnabled()])

	if _, err := os.Stat(cfg.DBPath); errors.Is(err, os.ErrNotExist) {
		fmt.Println("App database:      not created yet (run `auric migrate` or start the server)")
	} else if err != nil {
		return fmt.Errorf("stat app database: %w", err)
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		store, err := database.Open(ctx, cfg.DBPath)
		if err != nil {
			return fmt.Errorf("open app database: %w", err)
		}
		defer func() { _ = store.Close() }()
		if err := store.Ping(ctx); err != nil {
			return fmt.Errorf("ping app database: %w", err)
		}
		fmt.Println("App database:      reachable")
	}

	if st, err := os.Stat(cfg.WhatsAppDBPath); errors.Is(err, os.ErrNotExist) {
		fmt.Println("WhatsApp session:  no session file (not paired yet)")
	} else if err != nil {
		return fmt.Errorf("stat whatsapp database: %w", err)
	} else {
		fmt.Printf("WhatsApp session:  session file present (%d bytes); paired state is confirmed by the server, not by this file alone\n", st.Size())
	}
	fmt.Println("Live state:        run the server and GET /api/v1/status")
	return nil
}

// cmdMigrate applies the app database migrations and exits.
func cmdMigrate() error {
	cfg, log, err := load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store, err := database.Open(ctx, cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open app database: %w", err)
	}
	defer func() { _ = store.Close() }()
	if err := store.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate app database: %w", err)
	}
	log.Info("migrations applied", "db", cfg.DBPath)
	fmt.Println("migrations applied successfully")
	return nil
}

// newEngine builds the WhatsApp engine for the pair/logout commands.
func newEngine(ctx context.Context, cfg config.Config, log *slog.Logger) (whatsapp.Engine, error) {
	return bootstrap.NewWhatsAppEngine(ctx, cfg, log)
}

// cmdPair pairs a phone via QR. It prints each QR code string as it
// is issued and waits for the pairing to complete. The string is a QR
// payload, not a rendered image: render it with a QR renderer (for
// example a phone camera app that accepts pasted text, or a local
// `qrencode`-style tool) and scan it with WhatsApp > Linked devices.
func cmdPair() error {
	cfg, log, err := load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	engine, err := newEngine(ctx, cfg, log)
	if err != nil {
		return fmt.Errorf("build whatsapp engine: %w", err)
	}
	defer func() { _ = engine.Close() }()
	if engine.IsLoggedIn() {
		fmt.Println("already logged in: this device is paired")
		return nil
	}

	paired := make(chan struct{})
	engine.AddHandler(func(ctx context.Context, ev whatsapp.Event) bool {
		if ev.Kind == whatsapp.EventPairSuccess || ev.Kind == whatsapp.EventConnected {
			select {
			case <-paired:
			default:
				close(paired)
			}
		}
		return true
	})

	qrCh, err := engine.QRChannel(ctx)
	if err != nil {
		return fmt.Errorf("QR channel: %w", err)
	}
	connectErr := make(chan error, 1)
	go func() {
		connectErr <- engine.Connect(ctx)
	}()

	fmt.Println("Scan the QR code below with WhatsApp > Linked devices.")
	fmt.Println("The code is printed as text: render this string with a QR renderer,")
	fmt.Println("or paste it into a QR tool. A new code is printed when the old one expires.")
	for {
		select {
		case <-paired:
			fmt.Println("paired successfully")
			return nil
		case qr, ok := <-qrCh:
			if !ok {
				select {
				case err := <-connectErr:
					if err != nil {
						return fmt.Errorf("connect: %w", err)
					}
				default:
				}
				return errors.New("QR channel closed before pairing completed")
			}
			fmt.Println()
			fmt.Println(qr)
			fmt.Println()
		case err := <-connectErr:
			if err != nil {
				return fmt.Errorf("connect: %w", err)
			}
		case <-ctx.Done():
			return errors.New("pairing timed out after 3 minutes; run `auric pair` again for a fresh code")
		}
	}
}

// cmdLogout removes this device from the phone's linked devices.
func cmdLogout() error {
	cfg, log, err := load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	engine, err := newEngine(ctx, cfg, log)
	if err != nil {
		return fmt.Errorf("build whatsapp engine: %w", err)
	}
	defer func() { _ = engine.Close() }()
	if !engine.IsLoggedIn() {
		fmt.Println("not logged in: no paired device to log out")
		return nil
	}
	if err := engine.Logout(ctx); err != nil {
		return fmt.Errorf("logout: %w", err)
	}
	fmt.Println("logged out: this device was removed from the phone's linked devices")
	return nil
}
