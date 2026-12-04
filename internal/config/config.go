// Package config loads Auric configuration from environment variables
// with the AURIC_ prefix.
package config

import (
	"fmt"
	"os"
	"strings"
)

// Config is the application configuration.
type Config struct {
	HTTPAddr       string // e.g. ":8080"
	DataDir        string
	DBPath         string // app database (auric.db)
	WhatsAppDBPath string // protocol sqlstore database (whatsmeow.db), separate file
	LogLevel       string // debug|info|warn|error
	AuthToken      string // "" means auth disabled
}

func getEnv(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

// Load reads configuration from the environment, applying defaults.
// It does not create directories or open databases.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:       getEnv("AURIC_HTTP_ADDR", ":8080"),
		DataDir:        getEnv("AURIC_DATA_DIR", "./data"),
		DBPath:         getEnv("AURIC_DB_PATH", "data/auric.db"),
		WhatsAppDBPath: getEnv("AURIC_WHATSAPP_DB_PATH", "data/whatsmeow.db"),
		LogLevel:       strings.ToLower(getEnv("AURIC_LOG_LEVEL", "info")),
		AuthToken:      os.Getenv("AURIC_AUTH_TOKEN"), // empty = auth disabled
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks that the configuration is usable.
func (c Config) Validate() error {
	if strings.TrimSpace(c.HTTPAddr) == "" {
		return fmt.Errorf("config: HTTP_ADDR must not be empty")
	}
	if strings.TrimSpace(c.DataDir) == "" {
		return fmt.Errorf("config: DATA_DIR must not be empty")
	}
	if strings.TrimSpace(c.DBPath) == "" {
		return fmt.Errorf("config: DB_PATH must not be empty")
	}
	if strings.TrimSpace(c.WhatsAppDBPath) == "" {
		return fmt.Errorf("config: WHATSAPP_DB_PATH must not be empty")
	}
	switch strings.ToLower(c.LogLevel) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("config: LOG_LEVEL %q must be one of debug, info, warn, error", c.LogLevel)
	}
	if c.DBPath == c.WhatsAppDBPath {
		return fmt.Errorf("config: DB_PATH and WHATSAPP_DB_PATH must be different files")
	}
	return nil
}

// AuthEnabled reports whether bearer-token auth is configured.
// When false, callers must log a warning that auth is disabled.
func (c Config) AuthEnabled() bool {
	return c.AuthToken != ""
}
