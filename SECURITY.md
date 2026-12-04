# Auric — Security

## Threat model (Phase 1)

Auric is a single-user, single-account server. The assumed deployment
is local or on a private network. It is **not** hardened for the open
internet in Phase 1: there is no rate limiting, no TLS termination,
and auth is a single shared bearer token, off by default.

## Authentication

- **Bearer token.** Set `AURIC_AUTH_TOKEN` to a long random token.
  When set, `/api/v1/*` and `/ws` require
  `Authorization: Bearer <token>` (validated by
  `internal/platform/security.ValidateToken`, used by the transport
  middleware). `GET /healthz`, `GET /readyz`, and `GET /` are
  unauthenticated by design (liveness probes and the status page).
- **Default is auth disabled.** With no token the server logs a
  warning at startup:
  `auth disabled: AURIC_AUTH_TOKEN is not set; …`. Do not expose an
  unauthenticated instance beyond localhost.
- **No per-user accounts.** The token is a single shared secret.
  Rotate it by restarting with a new value. There is no login page,
  no sessions, no password storage.

## Secrets and files

- **Never commit `.env`.** `.env.example` is the template; a real
  `.env` (which may hold `AURIC_AUTH_TOKEN`) is gitignored.
- **Two SQLite files hold sensitive state** under `AURIC_DATA_DIR`
  (default `./data`, gitignored):
  - `auric.db` — message history, contacts, chats.
  - `whatsmeow.db` — the WhatsApp device identity and Signal session
    keys. **Anyone with this file can impersonate the linked
    device.** Protect it like a credential: restrictive filesystem
    permissions, encrypted backups, never in git, never in a shared
    volume you do not control.
- **Media keys are never stored.** `MediaKey` is kept only in memory
  by the adapter during a download and is never a column in the app
  DB (see DATABASE.md).
- **Logs.** Structured `slog` JSON to stdout. JIDs appear in logs
  (message ids, chat ids) — treat logs as containing personal data.
  Message bodies are not logged by the event processor or the
  adapter.

## Transport

- **No TLS in the app.** Terminate TLS in front of Auric (reverse
  proxy) for any non-local deployment.
- **WebSocket.** `/ws` upgrades only after the same Bearer check as
  the API. Per-client send buffer is 256 messages; slow clients are
  disconnected rather than allowed to grow memory or block the hub.
- **Request limits.** API routes have a 1 MB max-bytes limit
  (middleware returns 413 above it). There is no rate limiting in
  Phase 1 — add it before any public exposure.
- **Panic recovery.** Middleware recovers panics per request (→ 500,
  logged); a panicking handler does not take the server down.

## WhatsApp account risk

Auric speaks the unofficial WhatsApp Web protocol through whatsmeow.
That carries the usual risks of unofficial clients: WhatsApp may
rate-limit, temporarily ban, or disconnect the account
(`TemporaryBan`, `ClientOutdated`, `StreamReplaced` are first-class
connection states and move the session to `Failed`). Pairing is
linked-device only — Auric cannot create a WhatsApp account, and the
phone must stay a valid primary device. Use a secondary number for
testing if the account matters to you.

## What is NOT a security feature in Phase 1

- No end-to-end encryption work of Auric's own: Signal crypto lives
  inside whatsmeow/`libsignal`; Auric only passes keys through the
  adapter and never sees plaintext keys.
- No audit logging, no per-user authorization, no CSRF protection
  (no browser forms exist yet), no input validation beyond JID
  parsing and empty-body checks.
- `/metrics` is unauthenticated plain text; do not expose it publicly.

## Reporting

Security issues in Auric itself: open an issue or contact the
maintainer privately. Issues in whatsmeow belong upstream
(https://github.com/tulir/whatsmeow).
