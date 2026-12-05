# Get the Auric Android APK — install and use the app

Auric Android v0.2.0 — package `app.auric.chat`, Kotlin + Jetpack Compose.
This folder is the complete source: 21 Kotlin files, resources, Gradle
files, README, ROADMAP, and the GitHub Actions workflow below.

## What the APK is — and is not

- **It is** the full Auric UI, working on the phone: chat list with search,
  unread badges and online dots, chat detail with send/reply and read ticks,
  Updates/Status, Calls log, Settings and Profile, light/dark themes.
- **It is not yet a working WhatsApp client.** All chats, statuses and calls
  are fictional sample data held in memory (`data/SampleData.kt`); there is
  no live WhatsApp sync, no QR pairing, no persistence, no real calls or
  media. Those are the next steps (see ROADMAP.md). Install it to use and
  try the UI — not to message real contacts yet.

## Why Muse could not hand you an APK yet

Two sandbox blockers, both environmental — not bugs in this project — were
re-checked on 2026-12-05:

1. **Gradle cannot run in the Muse sandbox at all.** `gradle --no-daemon
   help` in an empty directory fails in seconds with “Could not receive a
   message from the daemon”. The daemon starts, the client cannot read its
   reply. This was already seen on 2026-12-04 and reproduced again today.
2. **The sandbox proxy breaks Maven downloads.** `androidx.compose.material3`
   1.3.0 comes back from Google's Maven mirror as a 290-byte stub AAR
   (manifest only); `androidx.core:core-ktx` downloads fine, so the mirror
   is only partly usable. Dependency resolution cannot complete here.

Both paths below build where Gradle and Maven actually work, so neither
blocker applies to them.

## Path A — Android Studio (fastest, ~5 minutes)

1. Open **this `android/` folder** in Android Studio (Hedgehog 2023.1.1 or
   newer; JDK 17 and SDK 34 are bundled/downloaded by the IDE).
2. Let the first Gradle sync finish (it downloads AGP 8.5.2, Kotlin 2.0.20
   and the AndroidX libraries — needs internet).
3. **Build → Build App Bundle(s) / APK(s) → Build APK(s)**. When it
   finishes, click **locate** — the file is
   `app/build/outputs/apk/debug/app-debug.apk`.
4. Or press **Run** with your phone connected by USB (USB debugging on) to
   install it straight onto the phone.

Command-line equivalent, from this folder: `./gradlew assembleDebug`.

## Path B — GitHub Actions (no Android Studio needed)

1. Push this `android/` folder into your repo (see “Pushing the source”
   below). Copy `.github/workflows/build-apk.yml` from this folder to
   `.github/workflows/build-apk.yml` at the **repo root** first — GitHub
   only runs workflows from the repo root.
2. Push to `main`. In the repo, open the **Actions** tab → the
   “Build Auric Android APK” run → download the
   `auric-v0.2.0-debug-apk` artifact (kept 30 days). It is a zip
   containing `app-debug.apk`.
3. Or trigger it manually: Actions tab → “Build Auric Android APK” →
   **Run workflow**.

## Install the APK on your phone

- Copy `app-debug.apk` to the phone (USB, or any file transfer), tap it in
  the Files app, and allow “Install unknown apps” for that app if asked.
- Or over USB with `adb install app-debug.apk`.
- No signing or Play Store account is needed for a debug APK.

## Pushing the source

The GitHub app Muse uses still cannot write to `ayzalee/auric` — three
push attempts on 2026-12-04 all failed with `403 Resource not accessible
by integration`, and the repo still contains only its initial empty README
(checked 2026-12-05 via the public GitHub API: `pushed_at`
2026-12-04T16:08:16Z, size 0). Until that app access is fixed in GitHub
Settings → Applications → Meta Muse AI → Repository access, push from
your own computer:

```bash
git clone https://github.com/ayzalee/auric.git
# copy the android/ folder (and the Go backend from ../project/ if wanted) in,
# then:
git add android && git commit -m "Auric Android v0.1.0" && git push
```

A ready-made archive of this source is bundled alongside this file as
`auric-android-v0.1.0-source.tar.gz` when delivered by Muse.

## After the APK

Next steps, in order: open it in Android Studio and confirm the full build
(Compose UI compilation is the one part never verified in the sandbox);
then Room persistence, then wiring the UI to the Go backend in `../project/`
(QR pairing, real chats) — that is when it becomes a usable WhatsApp
client.
