# Auric — Database

## Two databases, never mixed

| File | Default path | Contents | Owned by |
|---|---|---|---|
| App DB | `data/auric.db` | Messages, contacts, chats, groups, receipts, media metadata, settings, accounts, sessions, scheduled messages, plugin metadata | `internal/infrastructure/database.Store` |
| Protocol DB | `data/whatsmeow.db` | whatsmeow sqlstore: device keys, Signal sessions, app-state sync keys, contacts cache, event/retry buffers | whatsmeow `store/sqlstore` (via the adapter) |

The two files must be different (`Config.Validate` rejects equal
paths). Deleting `whatsmeow.db` unpairs the device; deleting
`auric.db` wipes the app's message history. Both live under
`AURIC_DATA_DIR`.

## App DB

- **Driver:** `modernc.org/sqlite`, driver name `sqlite`. Pure Go,
  no CGO. (Do not use `mattn/go-sqlite3`.)
- **Migrations:** `internal/infrastructure/database/migrations/*.sql`,
  embedded with `go:embed`, applied in filename order by
  `Store.Migrate`, tracked in `schema_migrations(version INTEGER
  PRIMARY KEY, applied_at)`. Idempotent (`CREATE TABLE IF NOT
  EXISTS`); re-running `migrate` is a no-op.
- **Conventions:** timestamps are RFC3339Nano UTC text; booleans are
  `0`/`1`. SQL is standard SQL where avoidable.
- **Dialect:** `Store` carries a `dialect` field with a comment that
  Postgres support is a future dialect switch. SQLite is the only
  dialect in Phase 1.

## Schema (migration `001_initial.sql`)

### `accounts`
`id TEXT PRIMARY KEY`, `jid TEXT NOT NULL UNIQUE`, `display_name`,
`created_at`, `updated_at`.

### `sessions`
`id TEXT PRIMARY KEY`, `account_id TEXT REFERENCES accounts(id) ON
DELETE CASCADE`, `device_jid`, `state` (default `'disconnected'`),
`created_at`, `updated_at`. Index on `account_id`.

### `contacts`
`jid TEXT PRIMARY KEY`, `lid`, `push_name`, `full_name`,
`short_name`, `is_business INTEGER`, `updated_at`.

### `chats`
`id TEXT PRIMARY KEY`, `jid TEXT NOT NULL UNIQUE`, `type` (default
`'dm'`), `name`, `last_message_id`, `unread_count`,
`created_at`, `updated_at`.

### `messages`
`id TEXT PRIMARY KEY` (app id: `chatID:protocolID`),
`protocol_id`, `chat_id`, `sender_id`, `is_from_me`,
`type` (`text|image|video|audio|document|sticker|location|contact|
poll|unknown`), `body`, `quoted_id`, `timestamp`, `is_edited`,
`is_revoked`, `created_at`.

**Dedup:** `UNIQUE(chat_id, protocol_id)`. Inserts use
`ON CONFLICT DO NOTHING` and check rows affected, so a redelivered
message is a no-op, not an error.

Indexes: `(chat_id, timestamp, id)`, `(sender_id)`.

### `receipts`
`id INTEGER PRIMARY KEY AUTOINCREMENT`, `message_id`, `chat_id`,
`sender_id`, `kind` (`delivered|read|played`), `timestamp`.
`UNIQUE(message_id, sender_id, kind)`. Index on `message_id`.

### `media`
`id TEXT PRIMARY KEY`, `message_id`, `kind`, `mime_type`, `url`,
`direct_path`, `local_path`, `file_sha256 BLOB`, `size`,
`created_at`. Index on `message_id`.

**Media keys are NOT stored here.** `MediaKey` is kept only in
memory by the adapter during a download (Phase 2) and is never a
column in the app DB, by design. Media download itself is not
implemented in Phase 1 — only this metadata is persisted.

### `groups`
`jid TEXT PRIMARY KEY`, `name`, `description`, `created_at`,
`updated_at`.

### `group_participants`
`group_jid REFERENCES groups(jid) ON DELETE CASCADE`,
`participant_jid`, `PRIMARY KEY (group_jid, participant_jid)`.

### `settings`
`key TEXT PRIMARY KEY`, `value`, `updated_at`. (`Store.GetSetting` /
`SetSetting`.)

### `scheduled_messages`
`id TEXT PRIMARY KEY`, `chat_id`, `body`, `send_at`, `status`
(default `'pending'`), `created_at`. Index on `(send_at, status)`.

**Scheduling execution is Phase 3.** The table exists in Phase 1 so
scheduled messages can be recorded, not so they can be sent yet —
nothing reads this table to send anything.

### `plugin_meta`
`plugin`, `key`, `value`, `updated_at`,
`PRIMARY KEY (plugin, key)`.

## Repositories

`internal/infrastructure/database/repository.go` — all methods are
`ctx`-first and wrap errors with `%w`:

`SaveMessage`, `SaveMessageWithReceipts` (one transaction: message +
receipt rows), `GetMessage`, `GetMessageByProtocolID`,
`ListMessages(chatID, limit, offset)`, `SaveContact`, `GetContact`,
`ListContacts`, `SaveChat`, `GetChat`, `ListChats`, `SaveGroup`,
`GetGroup`, `ListGroups`, `SaveReceipt`, `ListReceipts`,
`SaveMedia`, `GetMedia`, `ListMediaByMessage`, `GetSetting`,
`SetSetting`, `SaveAccount`, `GetAccount`, `SaveSessionRecord`,
`SaveScheduledMessage`, `ListScheduledMessages`, `GetPluginMeta`,
`SetPluginMeta`.

`List*` methods clamp limits/offsets to sane bounds
(`normalizeLimitOffset`).

## Protocol DB (whatsmeow sqlstore)

Owned entirely by whatsmeow (`store/sqlstore`, schema v16). Auric
never reads or writes its tables directly — the adapter only opens
the container and passes the device to `whatsmeow.NewClient`. Its
schema is session/crypto only (device, identity keys, pre-keys,
sessions, sender keys, app-state sync keys, contacts cache, event
and retry buffers); it stores no message or chat history, which is
why the app DB exists.
