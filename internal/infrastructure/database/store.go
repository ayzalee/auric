// Package database is the app's SQLite persistence layer.
//
// It stores application data only (accounts, contacts, chats, messages,
// receipts, media metadata, groups, settings, scheduled messages,
// plugin metadata). The protocol library's sqlstore — protocol session
// and crypto state — uses a SEPARATE database file and is never mixed
// in here.
//
// SQL is standard SQL where avoidable so the Store can gain a Postgres
// dialect later; see the dialect field on Store.
package database

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store wraps a *sql.DB. The dialect field records which SQL dialect
// the store speaks ("sqlite" in Phase 1). Postgres support is a future
// dialect switch: repository methods must branch on it if/when a
// second dialect is added, rather than assuming SQLite-only syntax.
type Store struct {
	db      *sql.DB
	dialect string
}

// Dialect returns the SQL dialect this store speaks.
func (s *Store) Dialect() string { return s.dialect }

// DB returns the underlying *sql.DB for callers that need to run a
// transaction spanning repository methods (e.g. the messaging service's
// persist-then-ACK path). Prefer the repository methods where possible.
func (s *Store) DB() *sql.DB { return s.db }

// Open opens (creating parent directories and the file if needed) the
// SQLite database at path and verifies connectivity. Call Migrate
// after Open. path may be ":memory:" for tests.
func Open(ctx context.Context, path string) (*Store, error) {
	dsn := dsnForPath(path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("database: open %s: %w", path, err)
	}
	// SQLite is a single-file database: one open connection avoids
	// "database is locked" errors from concurrent writers.
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("database: ping %s: %w", path, err)
	}
	return &Store{db: db, dialect: "sqlite"}, nil
}

func dsnForPath(path string) string {
	if path == ":memory:" {
		return "file::memory:?cache=shared"
	}
	// Pragmas: foreign keys on, WAL for concurrent readers, a busy
	// timeout so brief writer contention waits instead of failing.
	return "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
}

// Ping verifies the database is reachable.
func (s *Store) Ping(ctx context.Context) error {
	if err := s.db.PingContext(ctx); err != nil {
		return fmt.Errorf("database: ping: %w", err)
	}
	return nil
}

// Close closes the underlying database.
func (s *Store) Close() error {
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("database: close: %w", err)
	}
	return nil
}

// Migrate applies embedded migrations in filename order, tracking each
// applied version in schema_migrations(version INTEGER PRIMARY KEY,
// applied_at TEXT). It is idempotent: already-applied versions are
// skipped, so calling it twice (or on an up-to-date database) is safe.
func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("database: create schema_migrations: %w", err)
	}

	applied := map[int]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("database: list applied migrations: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			_ = rows.Close()
			return fmt.Errorf("database: scan applied migration: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("database: list applied migrations: %w", err)
	}
	_ = rows.Close()

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("database: read embedded migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		version, err := migrationVersion(name)
		if err != nil {
			return fmt.Errorf("database: migration %s: %w", name, err)
		}
		if applied[version] {
			continue
		}
		content, err := fs.ReadFile(migrationsFS, "migrations/"+name)
		if err != nil {
			return fmt.Errorf("database: read migration %s: %w", name, err)
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("database: begin migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, string(content)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("database: apply migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, applied_at) VALUES (?, ?)`,
			version, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("database: record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("database: commit migration %s: %w", name, err)
		}
		applied[version] = true
	}
	return nil
}

func migrationVersion(name string) (int, error) {
	// Filenames are "<version>_<name>.sql", e.g. "001_initial.sql".
	parts := strings.SplitN(name, "_", 2)
	if len(parts) != 2 {
		return 0, fmt.Errorf("invalid migration filename %q, want <version>_<name>.sql", name)
	}
	v, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, fmt.Errorf("invalid migration version in %q: %w", name, err)
	}
	return v, nil
}

// --- shared helpers ---

func nowText() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		// Tolerate plain RFC3339 / SQLite datetime strings on read.
		if t2, err2 := time.Parse(time.RFC3339, s); err2 == nil {
			return t2.UTC()
		}
		return time.Time{}
	}
	return t.UTC()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func generateID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Extremely unlikely; fall back to a timestamp-based id so the
		// caller still gets a unique-ish value instead of an error.
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
