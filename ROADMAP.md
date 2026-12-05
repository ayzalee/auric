# Auric — Roadmap

Phases are sequential. A phase is marked complete only for what is
actually built and verified; anything not done is listed under that
phase as outstanding, not silently carried forward.

## Phase 0 — Research (complete, 2026-12-04)

Architecture assessment of the reference implementations (whatsmeow,
HyperMeow, WhatsGo): layering, protocol surface, database scope, event
handling, weaknesses. Research only — no app code. Full assessment in
the goal's `hidden_files/architecture-assessment-draft.md`.

Outcome: build a server-based Go backend on upstream whatsmeow behind
a narrow adapter interface, with message/chat persistence, typed
events, bounded concurrency, and a real test suite — the things all
three references omit.

## Phase 1 — Server foundation (complete, 2026-12-04)

The Go server, protocol adapter, persistence, and transport. Verified:
`go build ./...`, `go vet ./...`, `gofmt -l .` clean,
`go test ./...` (92 tests, 20 packages) and `go test -race ./...`
pass in a clean environment; live smoke test (temp dir): migrate /
status / logout exit 0; `/healthz`, `/readyz`, `/api/v1/status`,
`/metrics`, `/` all 200; server reached `awaiting_pairing` against
the live WhatsApp Web endpoint; SIGTERM clean shutdown in ~2 ms.

Done:

- Config (`AURIC_*` env), `slog` JSON logging, pure-Go SQLite app DB
  with embedded migrations (12 tables), repositories.
- Domain types (message, contact, group, media, session state machine
  + capped exponential backoff with jitter).
- whatsmeow adapter behind the `Engine` interface (only package
  importing whatsmeow); persistence-before-ACK; text send, mark-read,
  presence, QR channel, pair-code via `PairPhone`, logout.
- Connection manager: state machine, reconnect loop, permanent
  disconnects → Failed, never retried.
- Event processor: per-chat ordered lanes, backpressure, no drops,
  sync persist path; dedup on `UNIQUE(chat_id, protocol_id)`.
- HTTP (`/healthz`, `/readyz`, `/api/v1/status`, `/metrics`, `/`,
  `/ws`), WebSocket hub, middleware (logging, recovery, 1 MB
  max-bytes, Bearer auth).
- Services: messaging, contacts, groups, media metadata;
  synchronization and notifications wired as no-op services that log
  "not yet implemented"; plugin registry (no plugins); scheduler
  (5-minute session-health log).
- CLI (`status`, `pair`, `logout`, `migrate`), `cmd/migrate`,
  Dockerfile, compose.yaml, Makefile, `.env.example`, CI
  (`.github/workflows/ci.yml`), docs, local git history.

Explicitly NOT done in Phase 1 (carried to later phases):

- Media download (no `Download` on the Engine interface).
- History sync / synchronization service (wired no-op).
- Notifications (wired no-op).
- No plugins ship; no chat UI. (The HTTP send-message endpoint is
  done — see Phase 2 above.)
- Pair-code CLI subcommand (engine method exists).
- Group read receipts lack a per-message sender.
- Live pairing end-to-end untested (server reached
  `awaiting_pairing`, real QR payload printed, no phone paired).
- `docker build` not verified (Docker not installed in the build VM).
- Scheduled-message execution (table exists, nothing sends).

## Phase 2 — Chat UI + media + sync (in progress)

Done 2026-12-05 — HTTP chat API (`internal/transport/http/api.go`,
103 tests across 20 packages): `POST /api/v1/messages` backed by
`messaging.Service` (persist-then-respond), `GET /api/v1/chats`,
`GET /api/v1/chats/{id}/messages` (chronological),
`POST /api/v1/chats/{id}/read`, `GET /api/v1/contacts`, with
`limit`/`offset` pagination (default 50, cap 200) and the same Bearer
auth as `/api/v1/status`. The Engine interface was not changed.

Still to do:

- React + TypeScript + Vite + Tailwind frontend in `frontend/`
  (currently a README only): chat list, chat view, message send,
  pairing page rendering the QR code from `/ws`.
- Media download through the adapter: fetch, decrypt, verify
  (SHA-256/HMAC), store to disk, serve via HTTP. Add a `Download`
  method to the Engine interface (deliberately deferred in Phase 1).
- History sync: consume `EventHistorySync`, persist contacts/chats/
  messages from sync, surface progress.
- Pair-code CLI: `auric pair --code <phone>`.
- Live pairing end-to-end test with a real phone (QR scan → connected
  → send/receive a text message round-trip).
- Verify `docker build` and `docker compose up` on a machine with
  Docker.
- Group read receipts: per-message sender in `MarkRead`.

## Phase 3 — Scheduling, notifications, plugins

- Scheduled-message execution from the `scheduled_messages` table
  (send at `send_at`, status tracking, retries).
- Notifications service: real delivery (push/webhook — mechanism TBD),
  reply/mark-read from notification.
- First real plugin(s) against the registry; plugin metadata usage.
- Postgres dialect switch for the app store (the `dialect` field is
  already there; SQLite stays the default).

## Phase 4 — Polish, scale, hardening

- Message search (full-text over the app DB), per-chat media/links/
  docs views, starred messages.
- Multi-device/session management, backup/restore of the app DB.
- Rate limiting, request validation hardening, audit logging.
- Performance: connection pooling review, large-history handling,
  WebSocket backpressure tuning.

## Phase 5 — Beyond the core client

- Calls (signalling only exists as events in whatsmeow; media is a
  separate project), status/stories, polls, reactions, edits at the
  UI level (protocol pieces already translate).
- Broadcast lists, communities, newsletters — as WhatsApp supports
  them through the adapter.
- Mobile companion app, if warranted; the server API is the contract
  for it.
