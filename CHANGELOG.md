# Changelog

All notable changes to Auric. Dates are UTC. The brand is provisional.

## [Unreleased] — Phase 2: chat HTTP API (2026-12-05)

### Added

- Chat HTTP API (`internal/transport/http/api.go`), all behind the
  same Bearer auth as `/api/v1/status`: `POST /api/v1/messages`
  (201 with the sent message; 400 on empty body / bad JID, 502 on
  engine send failure, 503 when messaging is unavailable),
  `GET /api/v1/chats`, `GET /api/v1/chats/{id}/messages`
  (chronological), `POST /api/v1/chats/{id}/read` (400 when `ids`
  is empty), `GET /api/v1/contacts`. Pagination: `limit` default
  50, cap 200; `offset` default 0; invalid values are 400.
- Wiring via a `WithAPI` functional option on `http.New` (existing
  callers unchanged) plus a `SetAPI` method; narrow `MessageSender`
  / `StoreReader` interfaces in the http package, so http never
  imports the database package or any protocol type. Bootstrap
  adapts `*database.Store` to `StoreReader` and passes
  `messaging.Service` as the sender. The Engine interface was not
  changed and the whatsmeow adapter was not touched.
- 11 new HTTP API tests (fakes for the new interfaces); total is
  now 103 tests across 20 packages, all passing.

### Changed

- The index page (`GET /`) now also lists the Phase 2 chat API
  endpoints; it is still labelled a Phase 1 status page, not a
  chat UI.

## [0.1.0] — 2026-12-04 — Phase 1: server foundation

First working server. No chat UI; the only frontend is the status
page at `GET /`.

### Added

- WhatsApp adapter (`internal/infrastructure/whatsapp`): whatsmeow
  behind the `Engine` interface — connect, QR channel, pair-code via
  `PairPhone`, logout, text send, mark-read, presence; typed events
  with persistence-before-ACK.
- Connection manager: session state machine, capped exponential
  backoff with jitter, reconnect loop, permanent disconnects go to
  `Failed` and are never retried.
- Event processor: per-chat ordered lanes, backpressure, no drops,
  synchronous persist path.
- SQLite app database (`modernc.org/sqlite`): embedded migrations,
  12 tables, repositories; message dedup on `UNIQUE(chat_id,
  protocol_id)`.
- HTTP server: `/healthz`, `/readyz`, `/api/v1/status`, `/metrics`
  (plain text), `/` status page; WebSocket hub at `/ws`; middleware
  (logging, recovery, 1 MB max-bytes, Bearer auth).
- Services: messaging, contacts, groups, media metadata;
  synchronization and notifications wired as no-op services;
  plugin registry (no plugins); scheduler with a 5-minute
  session-health log.
- CLI: `auric status|pair|logout|migrate`; `cmd/migrate`.
- Dockerfile (multi-stage, Go 1.27 / distroless), `compose.yaml`,
  Makefile, `.env.example`, CI (`.github/workflows/ci.yml`).
- Docs: README, ROADMAP, ARCHITECTURE, DATABASE, SECURITY,
  CONTRIBUTING, CHANGELOG; `frontend/README.md` (Phase 2 placeholder).

### Fixed

- Shutdown while awaiting pairing waited out a 5 s grace period:
  the QR-forwarding goroutine and the adapter's QR goroutine both
  blocked on channels that only close on disconnect. Both now watch
  their context; live smoke-test shutdown is ~2 ms. Regression test
  `TestConnectionManagerShutdownWhileAwaitingPairing` added.

### Known limitations (see README/ROADMAP)

- Media download not implemented; no `Download` on the Engine
  interface.
- Synchronization and notifications are wired no-ops.
- No chat UI, no pair-code CLI subcommand. (The HTTP chat API is
  done in [Unreleased] above.)
- Group read receipts lack a per-message sender.
- Live pairing end-to-end untested (server reached
  `awaiting_pairing`; no phone paired).
- `docker build` not verified (Docker not installed in the build VM).
