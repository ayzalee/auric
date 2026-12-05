# Auric Android — Roadmap

## 0.1.0 — Sample UI build (this build, Dec 2026) ✅

- Complete Android Studio project (AGP 8.5.2, Kotlin 2.0.20, Compose BOM
  2024.09.00, SDK 34 / minSdk 24).
- Chats, chat detail with working send + simulated reply, Updates/Status
  with viewer, Calls log, Settings, Profile — all on fictional in-memory
  sample data.
- Original teal + gold light/dark theme, gradient initial avatars.
- JVM unit tests for the store and chat-list filter.

## Next: Room persistence

- Room database mirroring the backend's app tables (chats, messages with
  `UNIQUE(chat_id, protocol_id)` dedup, contacts, receipts, statuses).
- Replace `InMemoryChatStore` with a Room-backed repository behind the same
  API; keep `SampleData` only as a first-run seed behind a debug flag.
- Persist settings with DataStore (theme, notifications, read receipts).
- Migration strategy from the start (no destructive fallback in release).

## Next: Go-backend integration

- Pairing screen: WebSocket `qr` / pair-code flow, `pair_success`.
- Initial sync from `history_sync` events into Room.
- Live `message` / `receipt` / `presence` events over `GET /ws`.
- Real send path through the backend; ticks driven by real receipts.
- Connection-state banner (connecting / disconnected / logged out) driven
  by `GET /api/v1/status` and WS `connected` / `disconnected` events.
- Auth: Bearer token (`AURIC_AUTH_TOKEN`) stored via the secure credential
  flow, never in code.

## Next: Media and calls

- Media download/upload through backend media endpoints (to be specified;
  not in backend Phase 1).
- Image/audio message rendering and voice-message playback.
- Real voice/video calls (WebRTC path) — currently a simulated log only.

## Later

- Groups (create, manage, admin), broadcast lists, starred-messages view.
- Per-chat media / links / docs search, message search across chats.
- Push notifications with reply / mark-read actions.
- Chat backup/restore to a user-kept file, chat lock, polls, location
  sharing, contact cards.
- Tablet / foldable two-pane layout.
- Starred messages, per-chat wallpaper, message reactions and edits
  (backend support permitting).

## Explicitly out of scope

- Creating a standalone WhatsApp account (the backend is a linked-device
  companion; pairing always needs a phone with WhatsApp).
- Copying WhatsApp / WhatsGo branding, assets, or UI copy.
