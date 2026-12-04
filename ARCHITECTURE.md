# Auric — Architecture

## Overview

Auric is a server-based WhatsApp client in Go. A phone pairs as a
linked device; the server keeps the WhatsApp Web session, persists
messages, and serves them over HTTP/WebSocket. The chat UI (Phase 2)
is a separate React app that talks to this server.

The guiding constraint, taken from the Phase 0 assessment: the
protocol library is a library, not an application. All application
concerns — persistence, typed events, ordering, dedup, reconnect
policy, HTTP — live in Auric, behind one narrow boundary.

## Layering

```
cmd/                  entrypoints only (no business logic)
  server              load config -> engine -> bootstrap -> serve -> graceful shutdown
  cli                 status | pair | logout | migrate
  migrate             apply migrations, exit

internal/bootstrap    wires everything; owns App.Start/Shutdown ordering
internal/config       AURIC_* env config + Validate
internal/domain       plain Go structs, no external deps
  message             Message, Receipt, Type
  contact             Contact
  group               Group
  media               Media (no MediaKey column — see DATABASE.md)
  session             StateMachine + Backoff
internal/infrastructure
  database            Store (*sql.DB), embedded migrations, repositories
  logging             slog JSON logger constructor
  whatsapp            THE whatsmeow boundary (see below)
internal/platform
  events              Processor: per-chat ordered lanes, backpressure
  plugins             Registry (no plugins ship in Phase 1)
  scheduler           interval jobs (one job in Phase 1)
  security            bearer-token validation helper
  observability       atomic counters, plain-text /metrics
internal/services     messaging, contacts, groups, media,
                      synchronization (no-op), notifications (no-op)
internal/transport
  http                ServeMux: healthz, readyz, status, metrics, /, /ws
  websocket           Hub: register/unregister/broadcast, 256-deep buffers
  middleware          logging, recovery, max-bytes (1 MB), auth
```

## The whatsmeow boundary

`internal/infrastructure/whatsapp` is the **only** package that may
import `go.mau.fi/whatsmeow` (verified by
`grep -rn 'go.mau.fi/whatsmeow' --include='*.go' internal cmd` —
matches only inside that package).

It exposes:

- `Engine` — the interface the rest of the app uses: `Connect`,
  `Disconnect`, `IsConnected`, `IsLoggedIn`, `QRChannel`,
  `PairWithCode`, `Logout`, `SendMessage`, `MarkRead`, `SendPresence`,
  `AddHandler`, `Close`.
- `Event` / `EventKind` — typed inbound events with plain Go structs
  and string JIDs. No protobuf, no whatsmeow types above this package.
- `WhatsmeowEngine` — the adapter. It opens the whatsmeow sqlstore on
  SQLite (driver `sqlite`, separate file `whatsmeow.db`), loads the
  first device or creates one, and builds the whatsmeow client with
  `EnableAutoReconnect = false` (the ConnectionManager owns
  reconnects) and `SynchronousAck = true`.
- `ConnectionManager` — drives `domain/session.StateMachine` over an
  `Engine`, owns QR forwarding and the reconnect loop.

### Event translation

`translateEvents` in `whatsmeow.go` converts whatsmeow `types/events`
to typed `Event`s. It never panics on unexpected shapes: unknown event
types produce no events, and a message with an unrecognised payload
becomes type `unknown` with an empty body. One whatsmeow event can
expand to several typed events (a receipt covering many message ids
becomes one `Event` per id). Message translation unwraps
edited/ephemeral/view-once envelopes best-effort (`UnwrapRaw` plus a
local `unwrapProto` for the no-`RawMessage` case) and extracts text
from `Conversation`/`ExtendedTextMessage`, captions from image/video/
document messages, and the quoted id from `ContextInfo`.

Not translated in Phase 1 (returned as no events, ACKed, never a
crash): `UndecryptableMessage`, `GroupInfo`, `Contact`, newsletter and
call events, and other types outside the Phase 1 typed surface.

### Persistence-before-ACK

The adapter registers **one** handler with whatsmeow via
`AddEventHandlerWithSuccessStatus` and fans each event out to every
handler registered through `Engine.AddHandler`. It returns true to
whatsmeow only when **every** registered handler returned true. The
event processor's handler persists the message before returning true,
so a message is ACKed to WhatsApp only after durable storage; if any
handler returns false (e.g. the store write failed) the adapter
returns false and WhatsApp may redeliver the message. Handlers are
all still called even after one returns false, so state transitions
(e.g. `Connected`) still run when a persist fails.

### Pairing

- QR: `GetQRChannel` must be called before `Connect` when not logged
  in. The adapter wraps the whatsmeow QR channel (buffer 8) and
  closes its output on pairing success, timeout, error, or context
  cancellation.
- Pair code: upstream whatsmeow has no `PairWithCode`; the engine's
  `PairWithCode` is implemented via `PairPhone` (connect first,
  draining the QR channel in the background, then `PairPhone` with
  `PairClientChrome` / `"Chrome (Linux)"`). The 8-digit code expires
  when the QR codes run out (~160 s).

## Event processor

`internal/platform/events.Processor` routes inbound events to a
handler with per-chat ordering and backpressure:

- **Per-chat ordering:** events route by `ChatID` (empty → `"system"`
  lane) to a per-chat worker; each worker processes its lane
  sequentially; different chats run in parallel. Workers are created
  lazily and shut down on `Stop`.
- **Backpressure, no drops:** `Enqueue` blocks when the global queue
  (default 1024) or a per-chat queue (default 32) is full, and returns
  `ctx.Err()` on cancellation. There is no drop path. The only ways an
  event does not reach the handler are caller-context cancellation
  (returned as an error) or `Enqueue` after `Stop`
  (`ErrProcessorStopped`).
- **Synchronous path:** `ProcessSync` calls the handler directly and
  returns its error. The adapter's ACK path uses this, so a message is
  ACKed only after it is persisted.
- **Errors are never silent:** handler errors are logged at Error
  level with kind, chat, and message id; `Stop` drains with a 10 s
  deadline and logs if it expires.

### The two Event types

The contract's `Handler` signature takes `whatsapp.Event`, but the
processor was built before the whatsapp package existed, so
`internal/platform/events` defines its own `Event`/`Kind` with
exactly the contract's fields. `internal/bootstrap` converts between
them with `convertEvent` / `convertToWhatsApp` — mechanical field
copies (the kinds are distinct string types with identical values).
This is a known wart, not a semantic difference; a future cleanup can
make one a type alias of the other.

## Connection lifecycle

```
Disconnected -> Initializing -> Connecting -> AwaitingPairing -> Connected
                                     |              |                |
                                     v              v                v
                                  Failed       Reconnecting     ShuttingDown
                                     |              |                |
                                     +--> Initializing              v
                                                              Disconnected
```

- `ConnectionManager.Connect`: if already logged in, restores the
  session (no QR); otherwise obtains a QR channel, forwards codes via
  `onEvent`, and moves to `AwaitingPairing`. Pairing completes
  asynchronously on the `Connected` event.
- Transient disconnect (server-closed websocket): `Connected →
  Reconnecting`, retries `Connect` with capped exponential backoff
  (`Base 1s, Max 60s, Factor 2, MaxAttempts 10, Jitter ±25%`); after
  `MaxAttempts` → `Failed`.
- Permanent disconnects (`LoggedOut`, `StreamReplaced`,
  `ClientOutdated`, `TemporaryBan`, `ConnectFailure`) — marked by the
  adapter with a `"permanent: …"` reason — go straight to `Failed`
  and are never retried.
- `Shutdown`: state → `ShuttingDown`, cancel the manager context
  (stops the reconnect loop and QR forwarding — see note below),
  engine disconnect + close, state machine → `Disconnected`.
  Idempotent.

**Shutdown/QR note (fixed in Phase 1 verification):** `forwardQR`
used to block on the QR channel alone, and the adapter's QR goroutine
blocked on the whatsmeow channel alone — but the whatsmeow channel
only closes on disconnect, which happens *after* the manager waits
for its goroutines. Shutdown therefore waited out its 5 s grace
period whenever the server was awaiting pairing. Both loops now also
watch their context (`forwardQR` takes the manager lifecycle ctx;
the adapter's QR goroutine selects on the `QRChannel` ctx), so
shutdown while awaiting pairing is immediate (measured ~2 ms in the
live smoke test). A regression test
(`TestConnectionManagerShutdownWhileAwaitingPairing`) covers it with a
never-closing QR channel.

## Persistence

- App DB: `data/auric.db`, pure-Go SQLite (`modernc.org/sqlite`,
  driver `sqlite`), embedded migrations, `schema_migrations` table,
  idempotent. See [DATABASE.md](DATABASE.md).
- Protocol DB: `data/whatsmeow.db`, the whatsmeow sqlstore (device
  keys, Signal sessions, app-state). Separate file, never mixed with
  the app DB.
- Message dedup: `UNIQUE(chat_id, protocol_id)`; the messaging
  handler persists a message (+ receipt rows if any) in one
  transaction with `INSERT … ON CONFLICT DO NOTHING` and checks rows
  affected.
- The `Store` carries a `dialect` field; Postgres is a future dialect
  switch, not a Phase 1 feature.

## Transport

- `net/http` ServeMux. Global middleware: request logging (slog,
  method/path/status/duration) and panic recovery (→ 500). API routes
  get a 1 MB max-bytes limit and Bearer auth when `AURIC_AUTH_TOKEN`
  is set.
- `GET /readyz` is 200 only when the DB answers a ping and the engine
  state is known; the status endpoint falls back to the last observed
  engine state with a 1 s timeout so a stalled adapter lock cannot
  stall the endpoint.
- WebSocket hub: bounded per-client send buffer (256); a slow client
  is disconnected and logged, never blocking the hub. Events are
  broadcast from bootstrap as JSON `{"type", "data", "at"}`.
- `/metrics` is plain-text `name value` lines from atomic counters —
  not Prometheus format.

## Startup / shutdown ordering (bootstrap)

`App.Start`: open DB → migrate → build services → start processor →
build HTTP server → register engine handler → start scheduler,
plugins, sync/notification services → start HTTP server → connect
through the manager (a failed first attempt is logged, not fatal).

`App.Shutdown`: cancel run context → stop HTTP server → stop
scheduler/plugins/services → drain processor → manager shutdown
(engine disconnect + close, state → Disconnected) → close DB.
Errors from independent steps are joined.

## What the architecture deliberately does NOT do (Phase 1)

- No media download (no `Download` on `Engine`).
- No history-sync consumption beyond emitting the event.
- No offline send queue, no message search index.
- Single WhatsApp account / single device per server process.
- No horizontal scaling story yet (one process, two SQLite files).
