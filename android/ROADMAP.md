# Auric Android — Roadmap

## 0.1.0 — Sample UI build (this build, Dec 2026) ✅

- Complete Android Studio project (AGP 8.5.2, Kotlin 2.0.20, Compose BOM
  2024.09.00, SDK 34 / minSdk 24).
- Chats, chat detail with working send + simulated reply, Updates/Status
  with viewer, Calls log, Settings, Profile — all on fictional in-memory
  sample data.
- Original teal + gold light/dark theme, gradient initial avatars.
- JVM unit tests for the store and chat-list filter.

## 0.2.0 — Premium local build (this build, Dec 2026) ✅

- Room persistence (v1 database: chats, messages, contacts, statuses, calls,
  profile) with restore-on-start and debounced save; DataStore settings.
- Message reactions, starred-messages screen, forward to another chat,
  in-chat search, image messages via the gallery (Coil), hold-to-record
  voice messages with waveform + simulated playback.
- Group creation from the new-chat picker / Chats menu.
- Premium motion: springy bottom-nav indicator, animated list rows,
  fade+slide message entry, segmented status-viewer progress that advances
  through a contact's statuses, in-call overlay with live timer + mute /
  speaker toggles.
- Version bump to 0.2.0 (versionCode 2); APK workflow artifact renamed to
  `auric-v0.2.0-debug-apk`.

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
- Real voice-message audio capture/playback; image messages backed by real
  media instead of local gallery URIs.
- Real voice/video calls (WebRTC path) — currently a simulated log and
  overlay only.

## Later

- Broadcast lists, per-chat media / links / docs search, message search
  across chats.
- Push notifications with reply / mark-read actions.
- Chat backup/restore to a user-kept file, chat lock, polls, location
  sharing, contact cards.
- Tablet / foldable two-pane layout.
- Per-chat wallpaper, message edits (backend support permitting).

## Explicitly out of scope

- Creating a standalone WhatsApp account (the backend is a linked-device
  companion; pairing always needs a phone with WhatsApp).
- Copying WhatsApp / WhatsGo branding, assets, or UI copy.
