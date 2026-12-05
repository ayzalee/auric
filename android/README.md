# Auric — Android Client

**Auric** (provisional brand) is the Android client for the Elite
Next-Generation WhatsApp Client project. Kotlin + Jetpack Compose + Material 3,
single activity, Navigation Compose, clean architecture.

> **Status: sample build (0.1.0).** The UI is fully working against fictional
> sample data held in memory on the device. There is **no live WhatsApp
> connection yet** — no real sync, calls, or media. Everything that needs the
> network is labelled as not-yet-implemented in the UI and in
> [ROADMAP.md](ROADMAP.md). Nothing here pretends to be connected.

All branding, colours, icons and copy are original to Auric. No assets, code
or UI copy were taken from WhatsGo or any other client; WhatsGo was used only
as a layout reference (see the Phase 0 assessment in
`../hidden_files/architecture-assessment-draft.md`).

## What works (in this build)

- **Chats** — chat list with search (filters contacts and message text),
  unread badges, online dots, pinned chats first, last-message preview and
  time, muted/pinned indicators, typing indicator.
- **Chat detail** — message bubbles with timestamps and read ticks
  (sending → sent → delivered → read), text input that actually sends and
  appends a message, simulated contact reply with typing indicator, reply /
  star / copy / delete via long-press, mark-as-read on open (badge clears).
- **Long-press chat actions** — pin/unpin, archive/unarchive (with an
  Archived section), mute/unmute, mark read/unread, delete.
- **New chat** — pick a contact to open or create a chat.
- **Updates / Status** — recent and viewed statuses with gradient status
  rings, full-screen status viewer with a 5-second progress bar that marks
  the status viewed, add-your-own text status, sample channels with
  follow/unfollow.
- **Calls** — simulated call log (incoming / outgoing / missed, voice and
  video, durations) with All / Missed filters.
- **Settings & Profile** — working theme switch (System / Light / Dark,
  applies immediately), notification / read-receipt / enter-to-send toggles,
  editable profile name and about. Settings are kept **in memory only** in
  this build (see "Not yet implemented").
- **Design** — original deep-teal + gold palette with light and dark schemes,
  custom typography, gradient initial avatars (no bundled photos), press
  ripple, navigation transitions.

## What is explicitly NOT implemented

- **Live WhatsApp sync.** No connection to the Go backend, no QR pairing,
  no message history from a real account. All chats, statuses and calls are
  fictional sample data (`data/SampleData.kt`).
- **Persistence.** Chats, messages, settings and profile edits live in
  memory and reset when the app process dies. Room persistence is the next
  data step; the repository API (`data/ChatRepository.kt`) is the seam it
  will plug into.
- **Real calls.** Voice/video calling is not implemented; the Calls screen
  shows a simulated log and says so in the UI.
- **Media.** Photo / video / audio messages, emoji picker, voice recording
  and file attachments are not implemented; image/audio sample messages show
  a placeholder in the bubble.
- **Groups, starred messages view, per-chat media search, notifications,
  backup/restore, chat lock, polls, location sharing.** Not implemented;
  see [ROADMAP.md](ROADMAP.md).
- **Account flows.** Sign-in / sign-out, two-step verification, privacy
  controls and storage management show an honest "not yet implemented"
  dialog instead of a fake screen.

## Setup

Requirements:

- Android Studio Hedgehog (2023.1.1) or newer (tested target: Ladybug+)
- JDK 17 (bundled with Android Studio)
- Android SDK 34 (compileSdk 34, minSdk 24, targetSdk 34)
- Internet access on first build (Gradle downloads the wrapper distribution
  and dependencies from Google Maven / Maven Central)

```bash
# From this directory (android/):
./gradlew assembleDebug        # builds app/build/outputs/apk/debug/app-debug.apk
./gradlew testDebugUnitTest    # JVM unit tests (store + chat-list filter)
./gradlew :app:lintDebug       # Android Lint
```

Or open the `android/` folder in Android Studio and press **Run**.

No remote is configured and nothing is pushed anywhere by these commands.

## Architecture

```
app/src/main/java/app/auric/chat/
├── MainActivity.kt            # Single activity, Scaffold + bottom nav + NavHost
├── navigation/
│   └── AuricRoutes.kt         # Route constants, bottom-nav destinations
├── domain/model/
│   └── Models.kt              # Contact, Chat, Message, StatusUpdate, CallLogEntry…
├── data/
│   ├── SampleData.kt          # Fictional sample data, clearly marked as such
│   ├── ChatRepository.kt      # InMemoryChatStore + pure filterPreviews()
│   └── AvatarUtils.kt         # Avatar gradients / initials helpers
├── presentation/
│   ├── ChatListViewModel.kt   # Search, archive toggle, chat actions, unread total
│   ├── ChatDetailViewModel.kt # Send flow, tick progression, simulated reply
│   ├── OtherViewModels.kt     # Updates / Calls / Settings / Profile + SettingsStore
├── ui/
│   ├── theme/                 # Color.kt, Theme.kt, Type.kt (light + dark)
│   ├── components/            # Avatar, ChatListItem, MessageBubble, StatusRing…
│   ├── screens/               # ChatList, ChatDetail, Updates, Calls, Settings, Profile
│   └── TimeFormat.kt          # "14:32" / "Yesterday" / weekday / date
└── app/src/test/…/ChatRepositoryTest.kt
```

- **Presentation:** Compose screens observe `StateFlow`s from ViewModels.
- **Domain:** plain Kotlin data classes, no Android dependencies.
- **Data:** `InMemoryChatStore` (StateFlows) behind the `ChatRepository`
  object. The ViewModels only ever talk to the store, so swapping in Room
  or a network repository does not touch the UI.
- **Navigation:** Navigation Compose; bottom nav: Chats, Updates, Calls,
  Settings. Chat detail and the status viewer are pushed on top and hide
  the bottom bar.
- **Theming:** Material 3 light/dark schemes in `ui/theme`, plus an
  `AuricExtras` composition local for chat backgrounds and bubble colours.
  The theme mode is a `StateFlow` in `SettingsStore`, collected in
  `MainActivity`.

### Versions

AGP 8.5.2 · Kotlin 2.0.20 · Compose BOM 2024.09.00 · compileSdk/targetSdk 34 ·
minSdk 24 · Java 17. Version catalog: `gradle/libs.versions.toml`.

No experimental Compose APIs are used without an explicit `@OptIn`
(TopAppBar is the only opted-in one). No Coil/image-loading, no DataStore,
no Room yet — deliberately, to keep this first build small and verifiable.

## Intended Go-backend contract

The Go backend in `../project/` (Phase 1) exposes, on `AURIC_HTTP_ADDR`
(default `:8080`):

| Endpoint | Purpose |
|---|---|
| `GET /healthz` | `{"status":"ok"}` |
| `GET /readyz` | 200 when DB answers and engine state is known, else 503 |
| `GET /api/v1/status` | `{"state","connected","logged_in","uptime_seconds","started_at","ws_clients"}` (Bearer token when `AURIC_AUTH_TOKEN` is set) |
| `GET /metrics` | Plain-text counters |
| `GET /ws` | WebSocket; events are JSON `{"type","data","at"}` where `type` is `message`, `receipt`, `presence`, `connected`, `disconnected`, `logged_out`, `qr`, `pair_success` or `history_sync` |

Planned Android integration (not built yet):

1. **Pairing screen** — open `GET /ws`, show the `qr` event as a QR code
   (or the pair-code flow), wait for `pair_success`.
2. **Sync** — on `connected` / `history_sync`, replace `SampleData` with
   chats/messages from the backend and persist them in Room.
3. **Live updates** — `message` events append to the open chat (and bump
   unread), `receipt` events advance ticks, `presence` drives online/typing.
4. **Send** — the Android client will POST/WS-send text to the backend,
   which sends via the whatsmeow engine (`SendText`); the local tick
   progression in `ChatDetailViewModel` is then driven by real receipts.
5. **Media** — download/upload through the backend's media endpoints
   (not present in backend Phase 1; to be specified when built).

Until that integration lands, this app must not be presented as a working
WhatsApp client — it is a working **UI prototype with sample data**.

## License

MIT — see [LICENSE](LICENSE).
