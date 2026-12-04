-- 001: initial Auric app schema.
-- App tables only. The protocol library's sqlstore (protocol/session/crypto)
-- lives in a SEPARATE database file and must never be mixed in here.
-- Timestamps are stored as RFC3339Nano UTC text; booleans as 0/1.

CREATE TABLE IF NOT EXISTS accounts (
    id TEXT PRIMARY KEY,
    jid TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    device_jid TEXT NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT 'disconnected',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_account_id ON sessions(account_id);

CREATE TABLE IF NOT EXISTS contacts (
    jid TEXT PRIMARY KEY,
    lid TEXT NOT NULL DEFAULT '',
    push_name TEXT NOT NULL DEFAULT '',
    full_name TEXT NOT NULL DEFAULT '',
    short_name TEXT NOT NULL DEFAULT '',
    is_business INTEGER NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS chats (
    id TEXT PRIMARY KEY,
    jid TEXT NOT NULL UNIQUE,
    type TEXT NOT NULL DEFAULT 'dm',
    name TEXT NOT NULL DEFAULT '',
    last_message_id TEXT NOT NULL DEFAULT '',
    unread_count INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS messages (
    id TEXT PRIMARY KEY,
    protocol_id TEXT NOT NULL,
    chat_id TEXT NOT NULL,
    sender_id TEXT NOT NULL DEFAULT '',
    is_from_me INTEGER NOT NULL DEFAULT 0,
    type TEXT NOT NULL DEFAULT 'unknown',
    body TEXT NOT NULL DEFAULT '',
    quoted_id TEXT NOT NULL DEFAULT '',
    timestamp TEXT NOT NULL,
    is_edited INTEGER NOT NULL DEFAULT 0,
    is_revoked INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    UNIQUE(chat_id, protocol_id)
);
CREATE INDEX IF NOT EXISTS idx_messages_chat_timestamp ON messages(chat_id, timestamp, id);
CREATE INDEX IF NOT EXISTS idx_messages_sender ON messages(sender_id);

CREATE TABLE IF NOT EXISTS receipts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id TEXT NOT NULL,
    chat_id TEXT NOT NULL DEFAULT '',
    sender_id TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL,
    timestamp TEXT NOT NULL,
    UNIQUE(message_id, sender_id, kind)
);
CREATE INDEX IF NOT EXISTS idx_receipts_message_id ON receipts(message_id);

CREATE TABLE IF NOT EXISTS media (
    id TEXT PRIMARY KEY,
    message_id TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT '',
    mime_type TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL DEFAULT '',
    direct_path TEXT NOT NULL DEFAULT '',
    local_path TEXT NOT NULL DEFAULT '',
    file_sha256 BLOB,
    size INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_media_message_id ON media(message_id);

CREATE TABLE IF NOT EXISTS groups (
    jid TEXT PRIMARY KEY,
    name TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS group_participants (
    group_jid TEXT NOT NULL REFERENCES groups(jid) ON DELETE CASCADE,
    participant_jid TEXT NOT NULL,
    PRIMARY KEY (group_jid, participant_jid)
);

CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
);

-- Scheduling execution is Phase 3; this table exists in Phase 1 so
-- scheduled messages can be recorded, not so they can be sent yet.
CREATE TABLE IF NOT EXISTS scheduled_messages (
    id TEXT PRIMARY KEY,
    chat_id TEXT NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    send_at TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_scheduled_messages_send_at ON scheduled_messages(send_at, status);

CREATE TABLE IF NOT EXISTS plugin_meta (
    plugin TEXT NOT NULL,
    key TEXT NOT NULL,
    value TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    PRIMARY KEY (plugin, key)
);
