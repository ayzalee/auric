package database

import "time"

// Chat is an app-level chat (DM or group conversation) as stored locally.
// It is a database-layer type: there is no domain/chat package in the
// Phase 1 contract, so the shape lives here with the repository.
type Chat struct {
	ID            string
	JID           string
	Type          string // "dm" | "group" | "status" | ...
	Name          string
	LastMessageID string
	UnreadCount   int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Account is a linked WhatsApp account (one per device identity).
type Account struct {
	ID          string
	JID         string
	DisplayName string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// SessionRecord is a persisted connection-session row. It mirrors the
// session state machine's state as a string; the live state machine in
// internal/domain/session remains the authority at runtime.
type SessionRecord struct {
	ID        string
	AccountID string
	DeviceJID string
	State     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ScheduledMessage is a message recorded for future sending.
// Scheduling execution is Phase 3; in Phase 1 rows are only recorded.
type ScheduledMessage struct {
	ID        string
	ChatID    string
	Body      string
	SendAt    time.Time
	Status    string // pending|sent|cancelled|failed
	CreatedAt time.Time
}
