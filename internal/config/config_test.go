package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with no env: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.DataDir != "./data" {
		t.Errorf("DataDir = %q, want ./data", cfg.DataDir)
	}
	if cfg.DBPath != "data/auric.db" {
		t.Errorf("DBPath = %q, want data/auric.db", cfg.DBPath)
	}
	if cfg.WhatsAppDBPath != "data/whatsmeow.db" {
		t.Errorf("WhatsAppDBPath = %q, want data/whatsmeow.db", cfg.WhatsAppDBPath)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want info", cfg.LogLevel)
	}
	if cfg.AuthToken != "" {
		t.Errorf("AuthToken = %q, want empty", cfg.AuthToken)
	}
	if cfg.AuthEnabled() {
		t.Error("AuthEnabled() = true with empty token, want false")
	}
}

func TestLoadFromEnv(t *testing.T) {
	t.Setenv("AURIC_HTTP_ADDR", ":9090")
	t.Setenv("AURIC_DATA_DIR", "/tmp/auric-data")
	t.Setenv("AURIC_DB_PATH", "/tmp/auric-data/app.db")
	t.Setenv("AURIC_WHATSAPP_DB_PATH", "/tmp/auric-data/wa.db")
	t.Setenv("AURIC_LOG_LEVEL", "DEBUG")
	t.Setenv("AURIC_AUTH_TOKEN", "secret-token")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load(): %v", err)
	}
	if cfg.HTTPAddr != ":9090" || cfg.DataDir != "/tmp/auric-data" || cfg.DBPath != "/tmp/auric-data/app.db" ||
		cfg.WhatsAppDBPath != "/tmp/auric-data/wa.db" || cfg.LogLevel != "debug" || cfg.AuthToken != "secret-token" {
		t.Fatalf("Load() = %+v, unexpected values", cfg)
	}
	if !cfg.AuthEnabled() {
		t.Error("AuthEnabled() = false with token set, want true")
	}
}

func TestValidateBadLogLevel(t *testing.T) {
	t.Setenv("AURIC_LOG_LEVEL", "verbose")
	if _, err := Load(); err == nil {
		t.Error("Load() with LOG_LEVEL=verbose = nil error, want error")
	}
}

func TestValidateEmpty(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  Config
	}{
		{"empty HTTPAddr", Config{HTTPAddr: "", DataDir: "d", DBPath: "a.db", WhatsAppDBPath: "w.db", LogLevel: "info"}},
		{"empty DataDir", Config{HTTPAddr: ":8080", DataDir: "", DBPath: "a.db", WhatsAppDBPath: "w.db", LogLevel: "info"}},
		{"empty DBPath", Config{HTTPAddr: ":8080", DataDir: "d", DBPath: "", WhatsAppDBPath: "w.db", LogLevel: "info"}},
		{"empty WhatsAppDBPath", Config{HTTPAddr: ":8080", DataDir: "d", DBPath: "a.db", WhatsAppDBPath: "", LogLevel: "info"}},
		{"same DB paths", Config{HTTPAddr: ":8080", DataDir: "d", DBPath: "same.db", WhatsAppDBPath: "same.db", LogLevel: "info"}},
		{"bad level", Config{HTTPAddr: ":8080", DataDir: "d", DBPath: "a.db", WhatsAppDBPath: "w.db", LogLevel: "trace"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cfg.Validate(); err == nil {
				t.Error("Validate() = nil, want error")
			}
		})
	}
}

func TestValidateGoodLevels(t *testing.T) {
	for _, level := range []string{"debug", "info", "warn", "error", "INFO", "Warn"} {
		cfg := Config{HTTPAddr: ":8080", DataDir: "d", DBPath: "a.db", WhatsAppDBPath: "w.db", LogLevel: level}
		if err := cfg.Validate(); err != nil {
			t.Errorf("Validate() with level %q: %v", level, err)
		}
	}
}
