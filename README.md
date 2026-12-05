# Auric

**Auric** (provisional brand) is an original, server-based WhatsApp client
written in Go. It pairs a phone as a WhatsApp linked device, receives and
persists messages, and serves them over HTTP and WebSocket. The chat
frontend is a later phase; Phase 1 is the server, the protocol adapter,
and the persistence layer.

> **Status: Phase 1 complete (server only).** The server runs, pairs via
> QR code, receives and stores text messages, and serves status over
> HTTP/WebSocket. There is no chat UI yet — `GET /` is a small status
> page, not a chat interface. See
> [What is NOT implemented yet](#what-is-not-implemented-yet) and
> [ROADMAP.md](ROADMAP.md) for the honest list.

Auric is an independent implementation. It uses the upstream
[whatsmeow](https://github.com/tulir/whatsmeow) protocol library behind a
narrow adapter interface, and shares no code, branding, or UI with
whatsmeow, HyperMeow, or WhatsGo.

## Architecture

```
                    +------------------+
                    |  Phone (WhatsApp)|
                    +--------+---------+
                             | WhatsApp Web (wss + Noise)
                             v
              +-------------------------------+
              | internal/infrastructure/      |
              |   whatsapp (adapter)          |  <-- ONLY package that
              |   WhatsmeowEngine             |      imports whatsmeow
              +------+------------------------+
                     | typed whatsapp.Event (plain Go structs, string JIDs)
                     v
              +-------------------------------+
              | internal/platform/events      |  per-chat ordered lanes,
              |   Processor                   |  backpressure, no drops
              +------+------------------------+
                     | HandleEvent: persist in ONE tx
                     v
              +-------------------------------+      +------------------+
              | internal/services/messaging   |      | internal/services|
              | contacts / groups / media     +----->| contacts, groups |
              +------+------------------------+      +------------------+
                     |
                     v
        +-------------------------+       +---------------------------+
        | internal/infrastructure |       | internal/transport        |
        |   database (SQLite,     |       |   http (healthz, readyz,  |
        |   modernc.org/sqlite)   |       |   status, metrics) +      |
        |   app DB: auric.db      |       |   websocket (hub, /ws)    |
        +-------------------------+       +---------------------------+
        | separate file: whatsmeow.db (protocol session/crypto store) |
        +-------------------------------------------------------------+

        cmd/server  cmd/cli (status|pair|logout|migrate)  cmd/migrate
        internal/bootstrap wires everything; internal/domain/* are the
        plain domain types (message, contact, group, media, session).
```

Key design decisions (see [ARCHITECTURE.md](ARCHITECTURE.md)):

- **One whatsmeow boundary.** Only `internal/infrastructure/whatsapp`
  imports `go.mau.fi/whatsmeow`. Everything above it uses plain Go
  structs with string JIDs; no protobuf or whatsmeow type leaks out.
- **Persistence before ACK.** Inbound messages are ACKed to WhatsApp
  only after the event processor has durably stored them
  (`AddEventHandlerWithSuccessStatus`; the handler returns true only
  after a successful store write).
- **Two SQLite files.** App data (`auric.db`) and protocol session data
  (`whatsmeow.db`) are separate databases and are never mixed.
- **Pure-Go SQLite** (`modernc.org/sqlite`, driver `sqlite`). No CGO.

## Requirements

- Go **1.27** (module says `go 1.26`; the installed toolchain is
  go1.27.4). If Go is not on your PATH, point `make` at it:
  `make GO=$HOME/.local/go/bin/go build`.
- No other build tools. Docker is optional (see below).

## Setup

```sh
git clone <repo> auric
cd auric
cp .env.example .env        # optional; defaults work for local use
make setup                  # go mod download + go mod tidy
make build                  # binaries in bin/: auric-server, auric, auric-migrate
```

## Running

```sh
make run                    # runs ./cmd/server on :8080 (or AURIC_HTTP_ADDR)
# or, after make build:
./bin/auric-server
```

On startup the server opens the app database, applies migrations,
builds the WhatsApp engine, and connects. If the device is not paired
yet it enters `awaiting_pairing` and serves QR codes (see below). A
failed first connect is logged, not fatal: the server keeps serving
status/health while offline.

Graceful shutdown on SIGINT/SIGTERM: the HTTP server stops, the event
processor drains, the connection manager disconnects, and the database
closes. Exit code 0 on a clean shutdown, 1 on a startup failure.

### CLI

The CLI shares config and databases with the server (same `AURIC_*`
environment, same files). It is a separate process and cannot see the
server's live in-memory state.

```sh
./bin/auric status    # config, database reachability, pairing file state
./bin/auric migrate   # apply app database migrations and exit
./bin/auric pair      # pair a phone (QR, see below)
./bin/auric logout    # remove this device from the phone's linked devices
```

## Pairing

1. Start the server (`make run`) or run `./bin/auric pair`.
2. The server reaches state `awaiting_pairing` and emits QR codes.
   `auric pair` prints each QR code **as a text string** (a QR payload,
   not a rendered image). Render it with a QR renderer — e.g.
   `qrencode` — or paste it into a QR tool, then scan it with
   WhatsApp > Linked devices. A new code is printed when the old one
   expires (first code 60s, then 20s each).
3. When the phone scans the code, the state moves to `connected`.
   Pairing state lives in `data/whatsmeow.db`; deleting `data/`
   unpairs the device.

Pair-code linking (8-digit code) is supported by the engine
(`PairWithCode`, via upstream `PairPhone`) but has no CLI subcommand
yet — see ROADMAP.md.

**Live pairing has not been tested end-to-end in this environment.**
The server was smoke-tested to `awaiting_pairing` with a live
websocket to `web.whatsapp.com` (connected, not logged in), and
`auric pair` printed a real QR payload, but no phone was paired
during Phase 1 verification. See ROADMAP.md.

## Configuration

All settings are `AURIC_*` environment variables (see
[.env.example](.env.example)):

| Variable | Default | Description |
|---|---|---|
| `AURIC_HTTP_ADDR` | `:8080` | Address the HTTP/WebSocket server listens on |
| `AURIC_DATA_DIR` | `./data` | Directory for local state (created if missing) |
| `AURIC_DB_PATH` | `data/auric.db` | App database (messages, contacts, chats, …) |
| `AURIC_WHATSAPP_DB_PATH` | `data/whatsmeow.db` | Protocol session database (adapter sqlstore). **Must differ from `AURIC_DB_PATH`.** |
| `AURIC_LOG_LEVEL` | `info` | `debug` \| `info` \| `warn` \| `error` |
| `AURIC_AUTH_TOKEN` | *(empty)* | Bearer token for `/api/v1/*` and `/ws`. Empty = auth **disabled** (startup logs a warning). Set a long random token for any shared deployment. |

## HTTP & WebSocket API

| Endpoint | Description |
|---|---|
| `GET /healthz` | `200 {"status":"ok"}` — no auth, no dependencies |
| `GET /readyz` | `200` only when the DB answers a ping and engine state is known; `503` otherwise |
| `GET /api/v1/status` | Connection state, logged-in flag, uptime (Bearer auth when configured) |
| `POST /api/v1/messages` | Send a text message: `{"to":"123@s.whatsapp.net","body":"hi"}` → `201` with the sent message; `400` on empty body / bad JID, `502` when the engine send fails, `503` when messaging is unavailable |
| `GET /api/v1/chats?limit&offset` | List chats, most recently updated first |
| `GET /api/v1/chats/{id}/messages?limit&offset` | Messages for a chat, chronological (oldest first); `{id}` is the chat JID |
| `POST /api/v1/chats/{id}/read` | Mark read: `{"ids":["<protocol-id>", ...]}` → `200`; `400` when `ids` is empty |
| `GET /api/v1/contacts?limit&offset` | List contacts, ordered by JID |
| `GET /metrics` | Plain-text counters, one `name value` line each (messages received/sent, events processed/failed, reconnects). Not Prometheus format. |
| `GET /ws` | WebSocket upgrade (Bearer auth when configured). Events are broadcast as JSON `{"type": ..., "data": {...}, "at": ...}`. Per-client send buffer is 256; slow clients are disconnected, never blocking the hub. |
| `GET /` | Tiny Phase 1 status page (HTML). **Not a chat UI.** |

List endpoints paginate with `limit` (default 50, capped at 200) and
`offset` (default 0); non-integer values, `limit < 1` and `offset < 0`
are `400`. List responses are `{"<items>": [...], "limit": 50,
"offset": 0, "count": n}`; the sent-message response is the message
object itself, with snake_case fields (`protocol_id`, `chat_id`,
`is_from_me`, …). All `/api/v1/*` routes use Bearer auth when
`AURIC_AUTH_TOKEN` is set (`401` without it).

```sh
curl -X POST localhost:8080/api/v1/messages \
  -H "Authorization: Bearer $AURIC_AUTH_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"to":"123@s.whatsapp.net","body":"hello from Auric"}'
curl localhost:8080/api/v1/chats?limit=20 \
  -H "Authorization: Bearer $AURIC_AUTH_TOKEN"
```

## What IS implemented (Phase 1)

- WhatsApp adapter (`WhatsmeowEngine`): connect/disconnect, QR
  channel, pair-code via `PairPhone`, logout, text send, mark-read,
  presence. Message translation unwraps edits/ephemeral/view-once
  envelopes best-effort; unknown payloads become type `unknown`
  (never a crash).
- Connection manager: session state machine
  (`disconnected → initializing → connecting → awaiting_pairing →
  connected`, plus `reconnecting`/`failed`/`shutting_down`), capped
  exponential backoff with ±25% jitter (max 10 attempts), permanent
  disconnects (`LoggedOut`, `StreamReplaced`, `ClientOutdated`,
  `TemporaryBan`, `ConnectFailure`) go straight to `Failed` and are
  never retried. The adapter never auto-reconnects; the manager owns
  reconnects.
- Event processor: per-chat ordered lanes (parallel across chats),
  backpressure (Enqueue blocks when full, never drops), synchronous
  persist-then-ACK path. Message dedup via `UNIQUE(chat_id,
  protocol_id)`.
- Persistence: SQLite app DB with embedded migrations; repositories
  for messages, receipts, contacts, chats, groups, media metadata,
  settings, accounts, sessions, scheduled messages, plugin metadata.
- HTTP + WebSocket server, middleware (logging, panic recovery,
  1 MB max-bytes on API routes, Bearer auth when configured).
- Phase 2 chat API: `POST /api/v1/messages` (send, via
  `messaging.Service`, persist-then-respond), `GET /api/v1/chats`,
  `GET /api/v1/chats/{id}/messages`, `POST /api/v1/chats/{id}/read`,
  `GET /api/v1/contacts`, with `limit`/`offset` pagination
  (default 50, cap 200).
- Services: messaging (send/persist/mark-read/list), contacts,
  groups, media metadata. Plugin registry, scheduler (one job: a
  5-minute session-health log), token-auth helper, plain-text
  metrics.
- CLI: `status`, `pair`, `logout`, `migrate`; `cmd/migrate` applies
  migrations and exits.
- Tests: 103 tests across 20 packages, `go test ./...` and
  `go test -race ./...` pass in a clean environment.

## What is NOT implemented yet

Honest list — none of these are stubbed to look done:

- **Media download.** No `Download` on the Engine interface and no
  download code. Only media *metadata* (URL, direct path, hashes,
  size) is persisted. Downloading (fetch, decrypt, verify, store to
  disk) is a Phase 2 item. Media keys are never stored in the app DB
  by design.
- **History sync / synchronization service.** The service exists as a
  wired `Start`/`Stop` that logs "not yet implemented"; no sync runs.
- **Notifications.** Same: wired, logs "not yet implemented", does
  nothing.
- **Plugins.** The registry works, but no plugins ship.
- **Chat UI.** No React app, no chat pages. Only the status page.
- **Pair-code CLI.** `PairWithCode` exists in the engine; there is no
  `auric pair --code <phone>` subcommand yet.
- **Group read receipts.** `MarkRead` carries no per-message sender,
  so group receipts go out without a participant attribute and may
  not mark every message read.
- **Live pairing end-to-end.** The server reached `awaiting_pairing`
  against the live WhatsApp Web endpoint and printed a real QR
  payload, but no phone was paired during Phase 1.
- **Scheduled-message execution.** The `scheduled_messages` table
  exists; nothing sends scheduled messages (Phase 3).
- **Postgres.** The store carries a `dialect` field; SQLite is the
  only dialect in Phase 1.

## Testing

```sh
make test          # go test ./...
make test-race     # go test -race ./...
make vet           # go vet ./...
make fmt           # gofmt -l -w . + vet
```

Tests run in a **clean environment** (CI uses `env -i`): several
config tests use `t.Setenv`, and leaked `AURIC_*` variables from the
shell can change defaults under test. Do not weaken the tests to
tolerate a dirty environment; keep CI clean instead.

## Docker

A multi-stage `Dockerfile` (Go 1.27 builder, distroless static
nonroot final image) and `compose.yaml` (app + named volume for
`/data`; Postgres commented out as future) are provided.

```sh
make docker-build   # docker build -t auric:latest .
docker compose up   # app on :8080, data in the auric-data volume
```

> **Not verified:** `docker build` has **not** been run — Docker is
> not installed in the build VM used for Phase 1. The Dockerfile is
> written but untested; verify it on a machine with Docker before
> relying on it.

## Project layout

```
cmd/server    server entrypoint (graceful shutdown, exit 0/1)
cmd/cli       auric CLI: status | pair | logout | migrate
cmd/migrate   apply migrations and exit
internal/bootstrap   wires config/logging/DB/engine/manager/processor/services/server
internal/config      AURIC_* env config
internal/domain      plain types: message, contact, group, media, session (state machine + backoff)
internal/infrastructure/database   Store, embedded migrations, repositories
internal/infrastructure/logging    slog JSON logger
internal/infrastructure/whatsapp   the ONLY whatsmeow package (adapter, Engine, ConnectionManager)
internal/platform/events           per-chat ordered event processor
internal/platform/plugins          plugin registry (no plugins ship)
internal/platform/scheduler        interval job scheduler
internal/platform/security         bearer-token helper
internal/platform/observability    atomic counters, plain-text /metrics
internal/services    messaging, contacts, groups, media, synchronization, notifications
internal/transport/http | websocket | middleware
frontend/          README only — the React app is Phase 2
```

## License

MIT — see [LICENSE](LICENSE).
