# Auric Android — Changelog

## 0.2.0 — Dec 2026

Premium local build. Still a sample build: fictional data, no live WhatsApp
sync, no real calls or media backend.

### Added

- Room persistence (database v1: chats, messages, contacts, statuses, calls,
  profile). `AuricApp` restores the snapshot on start, seeds Room on first
  run, and saves changes back debounced by 800 ms — chats and messages now
  survive a restart.
- DataStore Preferences settings: theme mode, notifications, read receipts
  and enter-to-send persist across restarts (same `SettingsStore` API).
- Message reactions (❤️ 😂 😮 😢 🙏 👍) via long-press, rendered as a chip
  on the bubble; tap again to remove.
- Starred-messages screen (Chats menu), newest first, tap to open the chat.
- Forward a message to another chat from the long-press menu.
- Search inside a chat (top-bar search icon).
- Image messages: pick a photo from the gallery, rendered with Coil.
- Voice messages: hold the mic to record (live timer + animated waveform),
  release to send; voice bubbles play back with simulated progress.
- Group creation: pick members and name the group from the new-chat picker
  or the Chats menu.
- Premium motion (`ui/motion/AuricMotion.kt`): springy bottom-nav indicator,
  animated chat-list rows, fade+slide message entry, segmented status-viewer
  progress advancing through a contact's statuses, in-call overlay with a
  live timer and mute / speaker toggles.
- Dependencies: Room 2.6.1 (KSP), DataStore Preferences 1.1.1, Coil Compose
  2.7.0, kotlinx-coroutines-android 1.8.1.

### Changed

- Version bumped to 0.2.0 (versionCode 2).
- APK workflow artifact renamed to `auric-v0.2.0-debug-apk`.
- `Message` gains `reaction`, `mediaUri` and `durationSeconds`;
  `MessageKind` gains `VOICE`.

## 0.1.0 — Dec 2026

- Complete Android Studio project (AGP 8.5.2, Kotlin 2.0.20, Compose BOM
  2024.09.00, SDK 34 / minSdk 24).
- Chats, chat detail with working send + simulated reply, Updates/Status
  with viewer, Calls log, Settings, Profile — all on fictional in-memory
  sample data.
- Original teal + gold light/dark theme, gradient initial avatars.
- JVM unit tests for the store and chat-list filter.
