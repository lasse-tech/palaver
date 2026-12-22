# Android app internals

Why the Android app (`android/`) is built the way it is. The overview and the
rejected alternatives (Capacitor, the LiveKit Android SDK) are in
docs/architecture.md, "Android client".

## Build

- **Gradle stays on 9.7.1** (`android/app/lint.xml`, #117, agreed with Lars).
  Gradle 9.8.0 would be right, but AGP 9.4.1 (latest stable, and
  9.5.0-alpha07 as well) and its Kotlin plugin call
  `Configuration.setVisible`, which 9.8.0 deprecates; with
  `org.gradle.warning.mode=fail` (`android/gradle.properties`) that breaks
  every build. `lint.xml` ignores only lint's notice about the newer Gradle.
  Remove the file and move to 9.8.0 once an AGP release no longer calls
  `setVisible`.
- **androidx.webkit is an alpha on purpose** (`gradle/libs.versions.toml`).
  Up to 1.17.0 the library's own lint check `MissingOnRenderProcessGone`
  reports the `: WebViewClient()` supertype call of every Kotlin subclass,
  even one that implements `onRenderProcessGone` (`MainActivity.PageClient`
  does). 1.18.0-alpha01 and later skip supertype and delegation calls. Move
  to 1.18.0 once it is stable.
- Warnings are errors, Gradle's own deprecation warnings included
  (`gradle.properties`).
- AGP 9 brings Kotlin along (built-in Kotlin): no separate Kotlin plugin
  (`android/build.gradle.kts`).
- `versionCode` follows from the one version in `client/package.json`
  (`app/build.gradle.kts`): `(major * 1_000_000 + minor * 1_000 + patch) * 100`
  plus N for `-rc.N` (1–98) and 99 for the release, so every pre-release and
  release counts up and the release follows its pre-releases (the internal
  store offers the highest code as the update). Only `-rc.N` suffixes build.
- Release signing reads `palaver*` properties from
  `~/.gradle/gradle.properties`, never from the repo or the command line.
  Without them the release build stays unsigned.
- No ProGuard rules (`proguard-rules.pro`): the bridge uses WebViewCompat's
  message listener, not reflection, and Bouncy Castle is only called
  directly (`SCrypt`).
- scrypt runs in Kotlin (`MasterKey.kt`, Bouncy Castle), not in the page:
  128 MiB of work memory that the WebView's JavaScript heap should not have
  to carry. `MasterKeyTest` checks it against a vector from Node 22's
  `crypto.scryptSync` with a password that is deliberately not in NFKC
  (decomposed "ä", the "ﬁ" ligature), so the normalization is checked too.

## Manifest, storage and network

- **No backup** (`AndroidManifest.xml`, `res/xml/data_extraction_rules.xml`,
  `res/xml/backup_rules.xml`): the stored session (`SessionStore.kt`,
  AES-256-GCM) is encrypted with a key that never leaves the Android
  Keystore. A restore or device transfer cannot bring that key along, so a
  backed-up session would be useless. A missing key (data restored
  elsewhere, Keystore reset) means signing in again.
- **HTTPS only** (`res/xml/network_security_config.xml`), except the
  loopback addresses the page's CSP also allows: a development server
  reached through `adb reverse`. `LinkFetcher.kt` (link previews) is
  HTTPS-only for the same reason.
- **Local network permission (Android 17, #17)**
  (`NativeBridge.localNetwork`, `Bridge.localNetwork`): private,
  link-local and unique local addresses count, and loopback too: a server
  reached through a tunnel (`adb reverse`, SSH) announces its media
  addresses in the local network. Hosts are resolved on their own executor
  so slow name lookups hold up nothing else.
- Native strings (`res/values/strings.xml`) cover only what the system
  shows on its own (notification channels in the system settings). The
  page translates everything else, including the texts of its
  notifications, which it hands to the native side.
- The window theme (`res/values/themes.xml`) is light only so the WebView
  reports `prefers-color-scheme` from it; the page sets its own theme on top.

## WebView

- **JavaScript enabled** (`MainActivity`, lint `SetJavaScriptEnabled`):
  accepted by Lars on 2026-09-23 (#19). The UI is a Svelte app and cannot
  run without it; the WebView loads only the bundled files from the app's
  own origin via `WebViewAssetLoader`, opens other links outside the app,
  and the native bridge accepts messages from that origin only.
- **Kept running during a call** (`CallWebView`, #16): when the app leaves
  the screen the WebView tells Chromium its window is hidden, and Chromium
  then throttles the page like a background tab and stops its timers after
  a few seconds. Polling and LiveKit's keep-alive run on timers, so a call
  would slowly fall apart. While `keepRunning` is set the view reports its
  window as visible and keeps the renderer's priority, else Android may
  freeze it.
- **Font size (#55)**: the WebView leaves text at 100 % unless told;
  `textZoom` follows the system font scale when the setting
  `followFontScale` is on. A change of the system setting restarts the
  activity, which applies it anew.
- Backup keys and invite codes are copied with
  `ClipDescription.EXTRA_IS_SENSITIVE`, so they stay out of the clipboard
  preview.
- `index.html` has no page icon, which keeps the WebView from asking for
  `favicon.ico`.

## Calls and screen sharing

- **Foreground service** (`CallService`, #15/#16): without it Android
  freezes the app in the background and the call drops. Types: microphone
  while the app may record, media playback when only listening, media
  projection while sharing. Before Android 11 there is no microphone type,
  before 10 no types at all (`ServiceCompat` ignores them there).
- `CallService.update` always goes through `startForeground`, also on a
  running service: the system posts that notification asynchronously, so a
  direct `notify()` right after the first start could be overtaken by it
  and leave the older state showing.
- The share notification ("Du teilst deinen Bildschirm", with a stop
  button) is posted like a message notification, not as the service's own,
  so it needs the notification permission and goes when the share ends.
- **Order for MediaProjection (Android 14+)**: the system's consent dialog,
  then the foreground service in the media projection type, then the
  capture. `ScreenCapture.start` registers the projection callback before
  creating the virtual display, as Android 14+ requires.
- **Frames** (`ScreenCapture.kt`): paced by the page (the next JPEG goes
  out only after `frameDone`) and never faster than the chosen rate (long
  side 640–1920 px, at most 30 fps; the share sheet offers 720p/1080p at
  15/30 fps). Images the page is not ready for stay in the `ImageReader`,
  so the newest one still goes out when the screen stops changing. The
  reader is closed on the worker thread, never while it encodes. Rows may
  be padded: the bitmap is as wide as a row and cropped; the last row has
  no padding, so the buffer is filled up first.
- On the page side (`client/src/android/bridge.ts`, `captureScreen`) the
  canvas is sized before its stream starts: LiveKit publishes the track
  with the size its settings report at that moment.

## Camera

- `CAMERA` is asked for when the page first turns the camera on
  (`SystemDialogs.askCapture`, shared with the microphone). An app that
  declares it must also hold it to start the camera app, so "take a photo"
  (`takePhoto`) asks first.
- The camera pauses while the app is off the screen (`MainActivity.onStop` →
  event `background` → `Voice.pauseCamera`) and comes back with it. The
  foreground service therefore needs no camera type.

## Notifications

- Message notifications come only while the app runs: in a call the
  foreground service keeps it alive, otherwise Android freezes it soon
  after it leaves the screen (`Notifications.kt`).
- Reply and "mark as read" (`NotificationActions`, #55): the page does the
  work, since it holds the keys to encrypt and sign the reply. The
  notification goes either way, also when no page runs any more, so it does
  not spin forever. A reply's `PendingIntent` must be mutable (the system
  writes the typed text into it, `RemoteInput`); each channel and button
  gets its own request code, since the extras differ.
