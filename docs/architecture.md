# Palaver — Architecture

Status: **accepted**

A private, Discord-like chat for gamers: text channels, voice channels,
screen sharing and a simple permission model. It exists to show that a group
does not have to depend on Discord or TeamSpeak. Anyone can run a server for
their group (INSTALL.md); a client can be signed in to several at once.
The client must run on Windows, Linux (X11 and Wayland) and macOS.

## Sizing

| Parameter | Value |
|---|---|
| Users in voice at the same time | typically 8–25 |
| Server uplink | up to 1 Gbit/s, unthrottled |

## Decision

**WebRTC with a Selective Forwarding Unit (LiveKit), plus our own app server.**

A custom UDP protocol (Mumble-style) was considered and rejected: voice alone
would be feasible, but screen sharing would require building packetization,
NACK/FEC, keyframe requests, per-receiver congestion control, hardware encoder
integration and transport encryption ourselves. WebRTC provides all of that.

## Components

```
                ┌───────────────────────── server ─────────────────────────┐
                │                                                          │
 ┌────────┐ WSS │  ┌─────────────┐   issues join tokens   ┌─────────────┐  │
 │ Client ├─────┼─►│ App server  │───────────────────────►│  LiveKit    │  │
 │        │     │  │ text, users,│   (room admin API)     │  SFU + TURN │  │
 │        │     │  │ roles, chans│                        └──────▲──────┘  │
 │        │     │  └──────┬──────┘                               │         │
 │        │     │         │ SQL                                  │         │
 │        │     │  ┌──────▼──────┐                               │         │
 │        │     │  │ PostgreSQL  │                               │         │
 │        │     │  └─────────────┘                               │         │
 │        │     └────────────────────────────────────────────────┼─────────┘
 │        │  WebRTC (DTLS-SRTP over UDP, TCP/TLS fallback)       │
 │        ├──────────────────────────────────────────────────────┘
 └────────┘
```

### App server (ours)

Written in **Go** — same language as LiveKit, official LiveKit server SDK
(`github.com/livekit/server-sdk-go`), ships as a single binary.

- Own user accounts (no external identity provider), login, sessions
- Channels (text and voice), categories, ordering
- Text messages, history, attachments (later)
- Roles and permissions (see below)
- Presence: who is online, who sits in which voice channel, what they play
- Issues short-lived LiveKit join tokens whose grants reflect the user's
  permissions; kicks/mutes users via the LiveKit server API
- One WebSocket per client for events; REST for everything else. Events
  carry no content, only what changed (`server/internal/api/events.go`); the
  client fetches the details over REST, where permissions are checked as
  always. Code that changes something other clients show publishes it with
  `s.events.Publish(Event{Type: …}, audience)`; audiences are `everyone`,
  `admitted`, `admins`, `only(userID)` and `s.seeing(channel)`, evaluated per
  connection with its current permissions. After changing someone's roles or
  admission, call `s.events.Refresh(userID)` so their connections re-read
  them at once (otherwise within 25 s). Polling stays as the fallback while
  the socket is down.

### App server notes

Reasoning behind code in `server/internal/` that the code itself no longer
explains.

- **Event socket sign-in** (`api/events.go`, `handleEvents`): browsers
  cannot set headers on a WebSocket, and a token in the URL would end up in
  logs, so the client signs in with its first message
  (`{"type": "auth", "token": "…"}`). Limits: per IP address (IPv6: its
  /64) `eventsBurst` (20) connections at once, then one per `eventsEvery`
  (3 s), and `wideFactor` (4) times that per IPv6 /48; at most
  `eventsSigningIn` (64) waiting for their sign-in; at most
  `eventsPerUser` (10) per account, the oldest closes. A client whose queue
  (`eventsQueue`, 64) overflows is dropped and reloads everything when it
  reconnects. Each connection reloads its permissions with every ping
  (`eventsPing`, 25 s). `Run` closes all event connections on shutdown,
  since `http.Server.Shutdown` does not track hijacked ones. The voice
  watcher (`voiceWatch`, 3 s) runs apart from presence timeouts, so a slow
  LiveKit does not hold up presence.
- **Any origin** (`api/api.go`): authentication is a bearer token, never a
  cookie, so a foreign page cannot act on a user's behalf; the desktop
  renderer has an opaque origin and needs this. The same holds for the
  event socket.
- **Sign-in guards** (`api/guards.go`): Argon2id (`auth/password.go`, RFC
  9106's second recommendation) costs 64 MiB and a few hundred milliseconds
  per hash, so at most `hashSlots` (4) run at once. Per IP: `ipBurst` (30)
  sign-in requests, then one every 3 s (20 a minute); a sign-in takes two
  requests (parameters, then login). Failed logins and backup keys count
  per username *and* IP (#23), password checks while signed in per session:
  nobody can lock a stranger out, and successful sign-ins cost nothing. The
  login secret is a 256-bit scrypt result, so guessing across many
  addresses gets nowhere either. Picture decoding has its own slots
  (`pictureSlots`, 2; up to 128 MiB each). Behind a trusted proxy the client
  IP is the *last* `X-Forwarded-For` entry, the one nginx appended
  (`$proxy_add_x_forwarded_for`), not one the client made up.
- **Not telling which accounts exist** (`api/accounts.go`, `api/e2ee.go`):
  unknown usernames are verified against `dummyHash`, so login timing
  reveals nothing; login parameters and backup key slots for unknown
  accounts are made up but stable (`fakeBytes`); unknown names count against
  the rate limit too. The typed username goes into the log only when it is
  an account (a password typed into the wrong field must not end up there),
  and only someone who knows the password learns about a ban.
- **Last admin under concurrency** (`store/roles.go`, `lockAdmins`): under
  READ COMMITTED two admins banning each other at once would each still see
  the other as admin and leave none. Every transaction that ends in
  `ensureAdmin` first takes the advisory lock `adminLock` (two-key form,
  whose key space does not overlap the single-key locks on channel IDs in
  `AddChannelKeys`), so the second one sees the first one's change.
- **Overrides by non-admins** (`api/roles.go`,
  `handleSetChannelOverrides`): as on Discord, members who are not admins
  may change only flags they hold in that channel themselves, so
  `manage_channels` cannot hand out `view_channel` of a hidden channel (and
  with it the channel's keys) or `moderate`.
- **Short join tokens** (`voice/voice.go`, `TokenLifetime` = 5 min): clients
  ask for a new one for every join, and LiveKit hands connected participants
  fresh tokens with their current permissions by itself, so a token kept
  after a kick, ban or mute is soon useless. Whoever rejoins within that
  time is caught by the voice watcher (`applyVoice`). `Grant` denies
  publishing explicitly, since an empty source list would restrict nothing.
- **LiveKit occupancy** (`voice/occupancy.go`): every client asks every few
  seconds, LiveKit only every `occupancyTTL` (2 s); one caller asks while
  the others wait for its answer, and the lock is never held during the
  request. A failed request is not repeated for `occupancyBackoff` (5 s),
  so an outage does not queue up requests that each wait for the timeout.
  Reachability is logged once per change, or the log (and the admins' view
  of it) would fill up.
- **Message size** (`api/messages.go`): 4000 runes are at most 16 000 bytes
  of UTF-8, 24 000 once JSON escapes control characters, plus nonce and tag;
  base64 of the 32 KiB ciphertext limit still fits the 64 KiB request limit
  (`maxBodyBytes`).
- **Files** (`attach/attach.go`, `api/attachments.go`): the type is decided
  by content, never by the client's claim, and fixed for serving, so nothing
  uploaded is ever served as HTML or script; no SVG (it can carry script,
  also for link preview images, `api/preview.go`). Text, Markdown included,
  goes out as `text/plain` with a sandbox CSP and `nosniff`. A video's still
  is at most 64 KiB, the body size nginx lets through to the API by default.
  Transfer handlers extend their own deadlines past the server's 30 s
  timeouts for slow connections.
- **Reactions** (`store/reactions.go`): the server cannot tell encrypted
  emoji apart, so `MaxReactionsPerUser` also bounds duplicates; the message
  row is locked so concurrent reactions count correctly.
- **Pictures** (`avatar/avatar.go`): `MaxSide` (4096) is checked before
  decoding against decompression bombs (a decoded 4096 × 4096 16-bit PNG
  takes at most 128 MiB). Pictures are re-encoded from the decoded pixels,
  so no metadata (EXIF, GPS, comments) survives. The EXIF orientation
  (IFD0 only) is applied to the scaled-down result, never to the full-size
  picture.
- **Audit and direct messages** (`api/audit.go`): entries about direct
  messages are not written at all; admins do not see them, and who writes
  with whom is the two members' business alone.
- **`palaverd doctor`** (`cmd/palaverd/doctor.go`): warns about
  certificates expiring within `certWarnDays`, since certbot renews 30 days
  ahead and a shorter remainder means renewal is failing. The LiveKit check
  expects LiveKit's `OK` body, because nginx answers unknown paths with the
  web client and a 200 alone proves nothing. A failed check against the
  public address hints at hairpinning: behind a home router the server often
  cannot reach its own public address.

### LiveKit (media plane only)

- Apache-2.0, single Go binary, runs next to the app server
- One LiveKit room per voice channel
- Forwards audio/video without transcoding; with VP8, simulcast lets each
  viewer receive the screen-share layer their connection can handle, every
  layer encoded separately. VP9 and AV1 encode once, in one resolution
  (livekit-client publishes a screen share as L1T3; with simulcast on it sends
  three streams under one announced layer, which LiveKit drops, #77); the sender
  picks the codec in the settings (experimental; default "Automatisch": H.264,
  else AV1, where the device encodes it in hardware, else VP8). H.264 sends
  three layers like VP8. The setting "Stream-Debugging" (Erweitert) shows a
  panel above the call bar with what is sent and what arrives
  (`StreamStatsReader`, `lib/share.ts`; `components/StreamDebugPanel`)
- Cameras (VP8, 720p with simulcast) are subscribed like voices; LiveKit's
  adaptive stream sends each tile the layer its size needs, and nothing for
  tiles out of view. A camera is never on after joining, and it stops at once
  on leaving. With a camera on, the stage fits all tiles into view
  (`lib/tiles.ts`)
- Screens are not received until the viewer presses play: the client joins
  with `autoSubscribe: false` and subscribes voices itself. Each new share is
  received once, in the lowest layer, for a still (its first frame); stopping
  keeps the last frame seen as the still. One's own preview follows the same
  rule, so the sharer's machine draws nothing it does not need to
- Built-in TURN (TLS on 443) for clients behind restrictive NATs/firewalls

### Client

- **Electron** with `livekit-client` (Apache-2.0)
  - Full WebRTC stack including echo cancellation, noise suppression, AGC
  - Screen capture on Windows, X11, Wayland (via xdg-desktop-portal +
    PipeWire) and macOS (needs the Screen Recording permission) out of the box
  - macOS builds are signed with a Developer ID certificate under the hardened
    runtime (JIT and unsigned executable memory for V8, audio-input and camera
    for voice channels; `client/resources/entitlements.mac.plist`). `make
    dist-mac` notarizes and staples the DMG, so Gatekeeper clears it offline.
    Builds on a Mac without the certificate stay ad-hoc signed
    (`npm run dist:mac-adhoc`) and run on that Mac only.
  - Downside: memory footprint next to a running game (roughly 150–300 MB)
- Rejected: **Tauri** — relies on WebKitGTK on Linux, whose WebRTC and
  screen-capture support is insufficient
- Possible later: a native client (Rust or C++) against the same server and
  protocol, if Electron turns out to be too heavy
- Main process and build details: docs/desktop.md

### Android client

- The desktop client's renderer (Svelte UI, i18n, design tokens, WebCrypto
  code) in the Android System WebView, in a small Kotlin app (`android/`).
  The page is served from the APK's assets under the app's own https origin
  (`WebViewAssetLoader`), so CSP, `fetch` and WebRTC behave as on the desktop.
- Build constraints and platform details: docs/android.md.
- The renderer only knows `window.palaver` (`Bridge`). On Android a bridge
  script (`client/src/android/bridge.ts`) is injected before the page runs
  and talks to `NativeBridge.kt` over `WebViewCompat.addWebMessageListener`,
  restricted to the app's origin: session storage encrypted with an Android
  Keystore key, scrypt in Kotlin (Bouncy Castle), clipboard, file saving via
  the Storage Access Framework, links to the system browser, the back gesture.
- Narrow windows (< 700 px) get a phone layout: one column at a time
  (channels, channel, members) under a top bar.
- Rejected: **Capacitor**. Its Android library is built as part of the app
  and pins an older Android Gradle plugin, uses deprecated Gradle DSL and a
  lint baseline, and brings Cordova along; with warnings as errors that
  cannot pass, while the bridge needs only a dozen calls.
- Calls in the background: a foreground service (`CallService`, type
  microphone, or media playback when only listening) with an ongoing
  notification (channel, mute, leave) while in a voice channel. The
  foreground service alone is not enough: a hidden WebView throttles its
  page like a background tab (timers stop). `CallWebView` keeps reporting
  its window as visible and the renderer's priority important during a
  call. Message notifications are native (`Notifications.kt`); they come
  while the app runs, i.e. in the background only during a call. Push for a
  closed app waits for the server's event stream (#7).
- Screen sharing: the WebView has no `getDisplayMedia`. The app captures
  with MediaProjection (after the system's consent, with the service in
  the media projection type), encodes JPEG frames (long side 640–1920 px, up to
  30 fps, paced by the page) and posts them as ArrayBuffers; the page draws
  them into a canvas and publishes `captureStream()` as the participant's
  own screen share track. Rejected: the LiveKit Android SDK as a second
  participant (`<user>#screen`) — a second native WebRTC stack in the APK,
  its own join tokens and a participant that is not the user; the canvas
  costs some CPU and JPEG quality, but everyone sees the share like a
  desktop one, with no server change. No shared audio on Android.
- Android 17 guards connections into the local network, the WebView's
  own requests included: before the first request to a server whose host
  resolves to a private, link-local, unique local or loopback address
  (choosing it at sign-in, signing in, a QR sign-in, resuming a stored
  sign-in) and before joining voice when LiveKit does, the page explains
  why and the app asks for `ACCESS_LOCAL_NETWORK`
  (`lib/local-network.svelte.ts`).

### Web client

- The same renderer in the user's browser, served by nginx from the server
  it talks to (`https://<server>`, files in `/opt/palaver/web`,
  installed by the package `palaver-server`, INSTALL.md). The API stays at `/api/`; palaverd serves nothing
  outside it, so the web client takes over `/` without replacing anything.
  Same origin: no CORS, no server field at sign-in (`Bridge.server`).
- `client/src/web/` provides `window.palaver` from web APIs; `main.ts`
  imports the bridge before the renderer, because some renderer modules read
  it at load time. `npm run build:web` (`vite.web.config.ts`) builds
  `client/dist/web/` with relative asset paths and hashed file names, so
  one build serves at `/` and under a path (`palaver.social/palaver/`, #112).
- **scrypt**: WebCrypto has none. `@noble/hashes` (MIT, audited, no
  dependencies) in a module worker, so the page stays responsive;
  `make test` checks it byte for byte against Node's `crypto.scrypt`
  (NFKC as everywhere). Rejected: argon2/scrypt as WebAssembly — needs
  `'wasm-unsafe-eval'` in the CSP and buys little at these parameters.
- **X25519, Ed25519**: `lib/curves.ts` asks WebCrypto once per curve and loads
  `@noble/curves` (MIT, audited) only where it is missing (Safari before 18.4);
  `make test` compares both (`npm run check:curves`).
- **Session**: IndexedDB, AES-GCM under a key generated once as a
  non-extractable `CryptoKey` in the same database. That keeps token and
  identity from lying in storage as plain bytes and the key from being read
  out by script, but any script running in the origin can still use it, and
  whoever has the browser profile has both. Browsers offer web pages nothing
  like the OS keyring; the server details say "im Browser".
- Settings in `localStorage`; the theme needs no help (the design system's
  `data-theme` switch; native widgets follow `prefers-color-scheme`).
  Notifications through the Notification API; permission is asked when the
  user is in and whenever they turn notifications on (browsers want a user
  action for the prompt). Idle time from input events on the page.
- **Screen sharing**: the browser's own picker (`getDisplayMedia`, through
  LiveKit); the bridge hands the renderer one stand-in source so it starts at
  once, as with Wayland's portal. Browsers without it (phones) get no button
  (`Bridge.canShareScreen`).
- **Camera**: needs `camera=(self)` in the `Permissions-Policy` header of the snippet below; the Xbox has none
  (`Bridge.canUseCamera`).
- **Headers** (nginx snippet `palaver-web.conf` of the package, `deploy/palaver-server/`): a strict CSP without
  inline scripts; `connect-src` names the server's own name only (`wss://$host`), since
  LiveKit is reached under it (`wss://<name>/livekit`).
  `index.html` is `no-cache`, `/assets/` (hashed) cached for a year.
- **Trust**: the page comes from the server on every load. A server that
  turns hostile can ship code that reads keys and messages; the apps do not
  have this weakness. See docs/e2ee.md, "Limits".

### Xbox client

Series X|S only: the Xbox One's Jaguar CPU does not carry Chromium plus a
LiveKit video decode. The console sits in a living room, so the app reads,
watches and chats on a TV with a controller; it receives screen shares and
never sends one.

- **Why UWP and WebView2.** WebView2 has been available for Xbox apps since
  November 2023 and is hosted by a UWP/WinUI 2 app. The alternatives do not
  work: PWAs are not supported on Xbox and are not planned, the Edge browser on
  the console is not a product people install, and the old EdgeHTML WebView
  carries neither this renderer nor modern WebRTC. Non-game apps need no
  concept approval, so the Store route is open with a plain developer account —
  UWP *games* would have to go through ID@Xbox.
- **One product, two device families.** `xbox/Package.appxmanifest` carries the
  same identity as the desktop package (`client/package.json`, `build.appx`),
  so the Store lists one Palaver with a desktop and an Xbox package.
  A Store-signed app runs in retail mode next to games; Developer Mode is only
  needed to sideload own builds, and no retail game runs while it is active.
- **The renderer ships in the package**, like Android's: `npm run build:xbox`
  builds the web client from its own entry (`client/src/xbox/`) into
  `client/dist/xbox`, the project packs it as `www`, and WebView2 serves it as
  `https://app.palaver.example` (`SetVirtualHostNameToFolderMapping`). The
  bridge is the web one (session in IndexedDB, scrypt in a worker) without a
  fixed server, so the login asks for one, as on desktop; the server answers
  any origin. The shell keeps the page inside the package and hands every other
  URL to the system.
- **The controller arrives as keys.** The Gamepad API is broken in WebView2
  (WebView2Feedback#4366, open, "this never worked"), but with mouse mode off
  (`RequiresPointerMode`) the console sends the buttons to the focused WebView
  as keydown events with the Windows virtual-key codes 195–218, repeating while
  held — the way Microsoft's Media-App-Samples-for-XBOX (WebView2) drive their
  pages (`directionalnavigation-1.0.0.0.js`). The bridge maps them to
  `Bridge.onGamepad` actions (`lib/gamepad.ts`): D-pad or left stick move, A
  accept, B back, X to the next stream tile, View to the channel list (Microsoft's
  TV guidance: View opens the navigation, Y is kept for search), Menu context
  menu, bumpers page; the shell does nothing for
  the controller. An earlier shell that polled `Windows.Gaming.Input` and
  swallowed these keys lost the controller whenever the browser, a separate
  process, had focus. The renderer sends a direction to the focused element as
  a synthetic arrow key first, which keeps the existing arrow-key widgets
  authoritative, and moves focus to the nearest element in that direction when
  no widget takes the key (cancels it or moves focus); radio groups and tabs
  are passed over without the key, as they select on it. A synthetic key has
  no default action, so "accept" clicks the focused element instead of sending
  Enter; B goes through the back handlers of Android's back gesture
  (`lib/back.ts`), then Escape. The keyCode is read despite its deprecation:
  gamepad buttons have no standard `key` or `code` value.
- **Input focus.** WinUI 2's WebView2 moves focus into the browser only when
  the control gains XAML focus while `CoreWebView2` exists (`WebView2.cpp`,
  `GotFocus` → `MoveFocus`). So the WebView becomes a tab stop and is focused
  only once the page has loaded; Microsoft's Xbox sample likewise focuses it
  only after `EnsureCoreWebView2Async`. Without browser focus there is no
  `:focus`, no focus ring, no controller and no keyboard.
- **No mouse.** UWP apps cannot use a USB mouse on Xbox; Microsoft enabled it
  for a few UWP games only and does not extend the list.
- **Viewport.** Measured on a Series console: XAML runs at 200% (960x540), but
  the stretched WebView2 gives the page 1280x720 CSS px at a device pixel ratio
  of 1.5 — above the 1100px breakpoint, so the member list stays. A WebView
  laid out larger and scaled down with a render transform was clipped to half
  its width and took no input.
- **Overscan.** The app takes the whole screen, so the page keeps 5% per edge
  free (Microsoft's TV-safe area): the bridge sets `data-tv` on the root, and
  `app.css` pads `#app` by the design system's `--pv-inset-*`, the way
  `MainActivity` pads the Android WebView natively.

### Renderer notes

Platform quirks behind code in `client/src/renderer/` that runs on every
client.

- **Form validation** (`lib/forms.ts`): forms carry `novalidate` and mark
  empty fields themselves, because Chromium's bubbles ("Please fill out
  this field.") speak the process locale, not Palaver's language setting
  (#13).
- **Touch vs. mouse** (`lib/pointer.svelte.ts`, `app.css`): touch means
  `hover: none` *and* `pointer: coarse`, because Electron on Linux reports
  `hover: none` with a mouse; a laptop with a touch screen still has a
  mouse. Touch screens keep `:hover` after a tap ("sticky hover", #18); the
  design system's `components.css` has its hover styles outside the hover
  query, so `app.css` undoes them for touch until the design system moves
  them (#10). On touch, dialogs do not focus a field by themselves
  (`Modal`), which would open the keyboard or a picker, and inputs keep at
  least 16 px, below which Android zooms in on focus (`Login.svelte`). A tap
  on the scrim closes a bottom sheet but not a dialog, where a stray click
  should not lose what was typed.
- **Video flicker on Windows** (`components/VideoTrack.svelte`, #49):
  Chromium on Windows hands a video to the GPU as an overlay and takes it
  back whenever something beside it repaints (an avatar's speaking ring),
  which flickers; the video gets a compositing layer of its own. A track is
  attached again only when the track or element really changes, since
  detaching and attaching resets the video.
- **Room events** (`lib/voice.svelte.ts`): unchanged screens keep their
  object, as every room event (someone speaking, push-to-talk muting and
  unmuting) passes through and a new object would redraw tiles around a
  running video. LiveKit follows the system's default devices on its own
  (Windows switches them often, also when a share adds its loopback), and a
  new microphone track starts open, so push-to-talk closes it again (#76).
  A refused microphone is not remembered as "muted", or the next join would
  neither try again nor ask for the permission.
- **Undecodable videos** (`components/Attachments.svelte`): a video that
  loads but shows no picture (HEVC without a hardware decoder, e.g. on
  Linux) would play its sound alone; it shows a placeholder with a note
  instead.
- **Emoji** (`lib/emoji.ts`, `components/ui/EmojiText.svelte`): a lone
  pictograph that defaults to text presentation gets U+FE0F, and colour
  emoji fonts come first, since text fonts draw some (❌) as plain glyphs.
- **Uploads** (`lib/api.ts`): `XMLHttpRequest`, because `fetch` cannot
  report upload progress. An HTML answer instead of palaverd's JSON comes
  from a proxy in front (a 502 while palaverd restarts, nginx without the
  attachments location) and is reported as such.
- **Settings over IPC**: `$state` objects are proxies, which IPC cannot
  clone; a plain copy goes to the bridge (`lib/settings.svelte.ts`,
  `lib/voice.svelte.ts`).
- **Quit hook** (`lib/quit.ts`): `App.svelte` has the one quit hook and runs
  everything from there; a second hook would report ready too early.

### Reporting to Dogan

Dogan is a separate service (closed, incūdex) that watches several Palaver
servers: https://www.lasse-tech.de/dogan/, on a different host than the
servers. palaverd reports to it once the server's owner agreed in the
client, or when `palaverd.env` enrolls it (`internal/dogan`, docs/dogan.md);
otherwise nothing is sent. `PALAVER_DOGAN_URL=off` turns it off entirely.

- **Consent and self-registration** (docs/dogan.md): the owner is asked
  once; on yes palaverd registers without a code and proves by a signed
  callback that it answers at its public address. Switching it off in the
  server details has Dogan delete everything about the server at once.
- **Enrollment** with a one-time code from Dogan (`PALAVER_DOGAN_ENROLL`), the
  operator's consent.
  palaverd makes an Ed25519 key once and keeps its seed in the database
  (`dogan_link`); a restart does not enroll again. A new code in the env
  file, or another Dogan URL, enrolls again with the same key.
- **Heartbeat** every minute (Dogan may change the interval), signed over
  `dogan/heartbeat/v1`, server ID, timestamp and the body's SHA-256. Never
  change that label: Dogan would reject every heartbeat.
- **Counts only**, never names or content: accounts (and waiting ones),
  users online (invisible ones left out), in voice, active and all voice channels,
  screen shares, messages in 24 h, attachment bytes; database latency and
  size, schema version, LiveKit reachable and its rooms, requests and 5xx
  answers in 5 minutes (counted in `ServeHTTP`), event connections.
- Dogan also checks from outside: `GET /api/registration` on
  `PALAVER_PUBLIC_URL`, LiveKit, and both TLS certificates.
- Palaver is AGPL, Dogan closed: palaverd keeps its own copy of the
  protocol and imports nothing from Dogan.

## Codecs and licensing

| Purpose | Codec / library | License |
|---|---|---|
| Voice | Opus (`libopus`) | BSD-3-Clause, royalty-free patent grants |
| Noise suppression | RNNoise / WebRTC NS | BSD-3-Clause |
| Echo cancellation, AGC | WebRTC APM (AEC3) | BSD-3-Clause |
| Screen share | VP8 / VP9 / AV1 | royalty-free |
| Screen share | H.264 (Chromium's encoders: the graphics card's, else OpenH264) | patent pool (Via LA, AVC license): free up to 100,000 units a year, then per unit; Lars licenses it when Palaver gets there |

Excluded for licensing reasons: AAC (all variants), AMR-WB, EVS. H.264 was excluded
too until 2026-09-25; the app already decoded it (MP4 attachments, Electron's FFmpeg).
Required attributions go into the About dialog credits.

## Permissions

Roles with a fixed set of flags; a user has one or more roles, and a channel
may override flags per role. Admins manage roles in the client (create,
rename, set flags, delete, assign to members). One role is the default:
invites without a role and approvals give it; it cannot be deleted (seeded
as `Mitglied`, renamable). The server refuses any change that would leave no
admitted, unbanned account with the `admin` flag (`last_admin`).

What a member may do in a channel: the flags of all their roles; then every
flag one of their roles is denied in that channel goes, then every flag one
of their roles is allowed there comes back (an allow beats a deny, as in
Discord). Overrides only touch the channel flags (`view_channel`,
`send_messages`, `connect`, `speak`, `screen_share`, `moderate`,
`attach_files`, `camera`); `admin` ignores them, and direct-message channels take none. The channel list carries the result per channel
(`permissions`), so the client greys out what is not allowed.
`store.ChannelViewers` is the one place that decides who may see a channel;
channel keys only go to those accounts (docs/e2ee.md).

| Flag | Meaning |
|---|---|
| `admin` | everything, including role management |
| `manage_channels` | create, rename, delete, reorder channels |
| `view_channel` | see the channel and read its history / hear it |
| `send_messages` | write in text channels |
| `connect` | join voice channels |
| `speak` | publish microphone audio, and the sound of a screen share |
| `screen_share` | publish a screen-share track |
| `camera` | publish a camera track |
| `moderate` | mute/kick others in voice, delete others' messages |

`connect`, `speak`, `screen_share` and `camera` map directly to LiveKit token grants
(`roomJoin`, `canPublish`, `canPublishSources`), so the SFU enforces them.
When roles or overrides change, palaverd applies the new permissions to
everyone in a voice channel through LiveKit's room service
(`UpdateParticipant`), and disconnects whoever may no longer be there.

Moderation (`moderate` in the voice channel): muting takes the microphone
source away from the member and mutes a published microphone track; it
holds in that channel only, and only for a member who is in it; it holds
after rejoining that channel until a moderator of the channel lifts it, the
member is banned or removed, or palaverd restarts (kept in memory, per
channel and member). A mute set elsewhere is neither seen nor lifted. Disconnecting uses `RemoveParticipant`. Moderators cannot act on
admins. Admins can ban an account (sessions end, it leaves voice, sign-in
and recovery answer `account_banned`, it drops out of the member list and
of channel keys; reversible) or remove it for good (messages stay without
author).

## Bandwidth estimate (server uplink)

Assumptions: 25 users in one channel, Opus at 48 kbit/s, screen share
1080p at 30 fps ≈ 4 Mbit/s for the top simulcast layer.

| Scenario | Server uplink |
|---|---|
| 3 people talking, 22 listening | ≈ 3.5 Mbit/s |
| Everyone talking at once (worst case) | ≈ 29 Mbit/s |
| 1 screen share, 24 viewers | ≈ 100 Mbit/s |
| 2 screen shares at 1080p60 (≈ 6 Mbit/s), 24 viewers each | ≈ 290 Mbit/s |
| 8 cameras seen as a grid by 8 people (≈ 0.5 Mbit/s each) | ≈ 28 Mbit/s |

The 1 Gbit/s uplink leaves ample headroom. Since an SFU forwards rather than
transcodes, CPU load on the server stays low.

## Network requirements on the server

- DNS name with a TLS certificate
- 443/TCP — app server (HTTPS/WSS) and LiveKit TURN/TLS behind a reverse proxy
  or on separate hostnames
- 7881/TCP — LiveKit ICE over TCP fallback
- UDP port range for media (LiveKit default 50000–60000, or a single muxed
  UDP port)
- 3478/UDP — LiveKit STUN/TURN

A server is installed per INSTALL.md: one name, behind nginx, with LiveKit's
signalling at `/livekit/`. LiveKit's own TURN runs on
3478/UDP only, mainly so clients use it for STUN instead of the Google and
Twilio servers LiveKit hands out otherwise. **TURN/TLS is not enabled**
because nginx already owns 443. Clients behind UDP-blocking firewalls fall
back to ICE over TCP 7881. TURN/TLS needs either a separate IP/port or SNI
routing in nginx's stream module.

## Decisions log

| Date | Decision |
|---|---|
| 2026-09-22 | WebRTC + LiveKit SFU instead of a custom UDP protocol |
| 2026-09-22 | Electron client; Tauri rejected |
| 2026-09-22 | App server in Go |
| 2026-09-22 | Own user accounts, no Battle.net OAuth |
| 2026-09-22 | Product name: Palaver |
| 2026-09-23 | Client follows the Palaver design system (tokens, components, fonts bundled locally) |
| 2026-09-23 | Client UI in German and English, system language by default; dark/light/system theme |
| 2026-09-23 | macOS client (ad-hoc signed, built on the Mac); shortcuts use Cmd there |
| 2026-09-23 | Profile pictures stored in PostgreSQL as normalized 256 × 256 PNG; fetched with the session token, never public |
| 2026-09-23 | Server details view for every user (versions, database, limits, TLS, media path); server picture set by admins |
| 2026-09-23 | Optional sign-up without invite (`PALAVER_OPEN_REGISTRATION`); admins let each such account in, meanwhile it only reads the landing channel "Allgemein". Invites still admit at once. The client reopens the user's last text channel, never auto-joins voice |
| 2026-09-23 | Text messages end-to-end encrypted (docs/e2ee.md): scrypt-derived login secret and wrap key, X25519 identity, five single-use backup keys, per-channel keys handed out by members' clients; #Allgemein stays plain text |
| 2026-09-23 | Android client: the shared renderer in a WebView app with a native bridge; Capacitor rejected |
| 2026-09-23 | Android: calls in a foreground service with a WebView kept visible; screen sharing via MediaProjection frames drawn into a canvas track, not the LiveKit Android SDK |
| 2026-09-23 | Presence: clients report online/idle/dnd every 30 s, kept in palaverd's memory; voice channel occupancy comes from the LiveKit server API. Clients poll the member list every 10 s until the server can push (#7) |
| 2026-09-23 | Replies point at the answered message (`reply_to`, metadata the server sees); the server embeds the quoted message, still encrypted. Reactions are encrypted like messages (the server cannot count them, clients group them); adding or removing one gives the message a new revision, so polling picks it up |
| 2026-09-23 | Sign-in endpoints are rate limited in palaverd's memory (token buckets per IP and per username, failures only for usernames; at most 4 Argon2id hashes at once); the client IP comes from X-Forwarded-For only behind a trusted proxy. JPEG profile pictures are turned upright by their EXIF orientation before cropping |
| 2026-09-23 | E2EE version 2 (docs/e2ee.md): Ed25519-signed messages and reactions with the signing key derived from the identity key (nothing new to store or recover); key rotation by members' clients when a holder loses access, older versions handed to new members; password change and new backup keys while signed in |
| 2026-09-23 | Server push (#7): one WebSocket per client on `/api/events` (`golang.org/x/net/websocket`, already a dependency; RFC 6455's SHA-1 handshake would trip gosec in an own implementation). Content-free events per audience; sign-in with the first message; status reports over the socket; voice occupancy and presence timeouts watched in palaverd. Clients poll only while disconnected, and every 60 s as a safety net |
| 2026-09-23 | Channel overrides per role (deny, then allow; admins exempt), role management and a renamable default role; moderation in voice through LiveKit's room service (server mute kept in memory, disconnect); bans and account removal by admins |
| 2026-09-23 | Web client on the server's own origin (nginx serves `/opt/palaver/web`, `/api/` stays with palaverd): the renderer with a browser bridge, scrypt from `@noble/hashes` in a worker, the session in IndexedDB under a non-extractable key, the browser's picker for screen sharing, a strict CSP from nginx |
| 2026-09-23 | Link previews are built by the sender's device (Electron main process, Android natively; public http(s) addresses only, redirects checked, size and time capped, no cookies) from Open Graph / Twitter Card fields with `<title>` and the meta description as fallback, plus a thumbnail of at most 16 KiB. They travel inside the encrypted message, signed separately (docs/e2ee.md), and in the landing channel next to the text (migration 0012, checked by the server). Neither the server nor readers fetch links; the web client cannot fetch other sites and builds none. A setting turns it off |
| 2026-09-23 | Member list: a click opens the profile card, right click / long press / the menu key a context menu (profile, mention, copy username, manage; direct message once DMs exist). Message actions on hover are icons only (reaction, reply, forward, edit, delete); forwarding re-encrypts into another encrypted channel with a signed origin field (docs/e2ee.md). Messages sit closer together than the design system's Message (3px / 0 instead of 6px / 1px) |
| 2026-09-23 | Direct messages are text channels with `direct` set and exactly two members (`direct_channels`, one per pair, migration 0013). Roles and overrides do not apply: the two may read, and write while their role allows it and the other is still admitted; admins do not see others' conversations. `ChannelPermissions` and `ChannelViewers` carry the rule, so messages, keys, rotation and push work unchanged. Rename, delete and overrides are refused. A ban keeps the conversation readable for the other member but ends writing and rotates the key; a removed account leaves the conversation with "deleted account" |
| 2026-09-23 | Message of the day per text channel, set by admins (migration 0014): encrypted like a message under its own labels, plain in the landing channel; each change is a new revision, and the server records per member the newest revision seen. The client shows an unseen one as a card at the end of the timeline when the channel opens and marks it seen; the channel header shows it again on request |
| 2026-09-23 | Presence per session, not per account: each device reports its own status and the member list shows the combination (invisible, then do not disturb, then online over idle). Before, the last report won, so an idle second device (web tab, phone) flipped someone who was typing on the desktop to "Abwesend" every 30 s. Signing out drops that session's status |
| 2026-09-23 | Server dialog: a click on the server block shows the details (for admins "Erweitert" adds start time, uptime, clock offset, database, contents and rules; "Kopieren" copies what is visible); a right click (admins) opens the same dialog with the tabs Details and Name & Bild. The dialog keeps a fixed height, so it does not jump while loading or switching |
| 2026-09-23 | Screen sharing quality: the sharer picks Sparsam (720p15), Standard (1080p30), Scharf (1440p30, for text) or Flüssig (1080p60, for games); the client publishes it with two smaller simulcast layers (client/src/renderer/lib/share.ts), so each viewer caps what they receive (Automatisch/Hoch/Mittel/Niedrig) and adaptive stream picks the layer that fits the tile. Sound along only where it can be captured: Windows (Electron "loopback", asked for only when wanted, own output left out where Chromium supports restrictOwnAudio) and browsers (a tab's sound); Electron has no system sound on Linux and macOS. Viewers switch a stream's sound off per stream |
| 2026-09-23 | Streams in the voice view are small previews next to the members; one can fill the middle, and any can go full screen. Others' screens stop being received while Palaver has no focus (LiveKit setEnabled(false)), unless the viewer keeps that stream running ("Auch im Hintergrund zeigen"); defaults for all of this are in the settings |
| 2026-09-23 | In a voice channel, text channels stay usable: a click on one shows it in the middle while the call goes on, with a compact call panel (state, mute, deafen, leave) above the own account; a click on the panel or the voice channel returns to the voice view. Streams not on screen are paused by LiveKit's adaptive stream |
| 2026-09-23 | Failed sign-ins count per username and IP address, password checks while signed in per session; a single bucket per username let anyone lock a user out with one wrong login a minute (#23) |
| 2026-09-23 | The one-time key setup for accounts from before end-to-end encryption is gone (`POST /api/me/keys`, `salt: null`, the setup screen): no such accounts are left. Backup key slots are numbered 0–4 instead of carrying database IDs, so recovery parameters no longer tell real accounts from unknown ones (#27) |
| 2026-09-23 | A channel key that does not open for its recipient is dropped by the recipient's client (`DELETE /api/channels/{id}/keys/{version}`), so the members' clients seal it again; the server logs who wrote the broken slot. Before, a key holder could keep a member out of a channel by sealing garbage for them first (#33) |
| 2026-09-23 | Admins read palaverd's log in the client (server dialog, tab "Protokoll"): palaverd keeps the newest 1000 records in memory (`internal/logbuf`) next to writing them to stderr, now as slog's text format. The journal stays the full record; the buffer forgets on restart |
| 2026-09-23 | Tray icon for the desktop app (`client/src/main/tray.ts`): the mark with the presence badge of the design system (dot, crescent, dot with bar, ring; drawn by `scripts/build-tray-icons.js` into committed PNGs, template images for macOS), a menu with open, status, mute/deafen/leave while in a call, and quit; the renderer sends the texts and state. Closing hides to the tray only where one exists (Linux: a StatusNotifierWatcher on D-Bus), one instance per user, and logout, shutdown, SIGTERM and Ctrl+Q quit. Electron cannot send a symbolic icon name on Linux, so the icon stays in colour instead of following the panel theme. Lessons taken from Duktus, unseen and kreisel |
| 2026-09-23 | Desktop notifications really show: the Electron app's permission handler also allows `notifications` (without it Electron dropped them silently although `Notification.permission` said granted), the Notification objects stay referenced until closed (a collected one loses its click), and Windows gets its AppUserModelID. Messages the user was notified of put a dot on the tray icon until their channel's read marker passes them |
| 2026-09-23 | Members delete their own account (profile dialog, Security): confirmed with the current password like a password change, optionally with all their messages (deleted like single messages, so replies show "Deleted message"); the last admin cannot. The same renderer runs on the web and Android, which covers app stores that ask for deletion in the app and on the web (#40) |
| 2026-09-23 | Voice settings (tab Audio): devices, echo and noise suppression, push-to-talk. Electron's globalShortcut reports no key releases, so push-to-talk uses a global hook (`uiohook-napi`, N-API prebuilds for Linux, Windows and macOS, unpacked from the asar); where none works (Wayland, the web client, macOS without the accessibility permission) the renderer listens while Palaver has the focus. Without the key the microphone track sends silence instead of being muted, so others see the member as not speaking rather than muted, and speaking starts without a delay |
| 2026-09-23 | Event sounds: admins upload one Ogg Opus file per event in the server dialog (tab Klänge); palaverd stores them in the database, checks header, mono and length (`internal/sound`), and announces changes with the event `sounds`. Clients fetch each once per version into blob URLs and play them on the chosen output device; English only, each user can turn them off. Format and events: docs/sounds.md |
| 2026-09-23 | Updates while running: Palaver keeps running in the tray and a second start only shows the running window, so the desktop app watches the file it was started from and offers a restart once it changed. On Linux that file is the AppImage, found via /proc when the runtime does not set $APPIMAGE; the restart goes through bash outside the image (Electron's relauncher lives inside the image and vanishes with it), after closing every descriptor Chromium passes on. Signing out asks first everywhere |
| 2026-09-23 | Usernames are login names and stay private: the member list gives them to admins and the account itself only; everyone else knows members by their display name, which is now required and unique ignoring case (names given before stay). Mentions are stored as `<@user id>` inside the (encrypted) text and shown with the current display name; the composer suggests members on "@" and turns "@Display Name" into the ID on sending. Older messages keep their "@Name" text, recognised by display name only |
| 2026-09-23 | Voice channels have a chat (the same message endpoints, encrypted like a text channel), shown beside the tiles while in the call; on phones it takes the tiles' place. Files can be attached to messages in every chat: images (PNG, JPEG, GIF, WebP), videos (MP4, WebM), text and Markdown, up to 25 MiB each and 10 per message. They are **not** end-to-end encrypted (a wish, see docs/e2ee.md "Limits"): palaverd checks the type by content (`internal/attach`), stores them in PostgreSQL (migration 0016, `STORAGE EXTERNAL`, so range requests for video read slices with `substring`) and serves text only as `text/plain` with a sandbox CSP. A file is uploaded first and claimed by its message; unclaimed ones go after an hour, deleting the message deletes them. The ids are signed inside the encrypted message, so the server cannot swap files. Markdown is rendered by the client from marked's lexer into elements, never as HTML, and loads no images. New permission `attach_files` (bit 8), given to every role that may write |
| 2026-09-23 | Tray icons come from the design system's Tray asset group (copies in `client/resources/tray-src/`, 16 px drawn simplified, macOS template PNGs as delivered); `make tray-icons` renders the PNGs the client loads instead of drawing the mark itself. The badge colours are the design system's panel colours, chosen for ≥ 3:1 on light and dark panels |
| 2026-09-23 | The desktop app remembers across runs, in `userData/state.json` (`client/src/main/state.ts`): the window's monitor, position, size and maximized state (back on the primary monitor when that monitor is gone or its work area changed), the folder files were last attached from and the one an attachment was last saved to. Attaching on the desktop goes through the main process's open dialog for that (the file input cannot be told where to start); the web and Android keep the file input, whose pickers remember on their own |
| 2026-09-23 | Composer: "+" opens a menu (Bild, Video, Textdatei), each entry stating the formats and the size limit, and a note on the file count and missing end-to-end encryption; the line below the composer is gone. An emoji button beside it opens a full picker (emojibase data in the UI language, loaded on first use: categories, search by name and tags, recently used on this device). Reactions keep their short fixed list |
| 2026-09-23 | Message of the day: it now sits above the timeline instead of at its end, and the admin chooses how it goes away: automatically (seen once shown, as before) or after confirmation (`require_ack`, migration 0017: it comes back each time the channel opens until the member clicks "Gelesen"). The channel header keeps the height of its small button, so the timeline does not move when the button comes and goes. The hint lines below the composer are gone; what attachments accept stands in the "+" menu |
| 2026-09-23 | Messages are Markdown: the message of the day and every chat (text channels, DMs, landing channel, voice chat) render through marked's lexer (already used for Markdown attachments) with GFM and `breaks` (one newline is one line break), turned into the same element tree as attachments, never HTML: raw HTML shows as text, images show as links, links open outside for http(s)/mailto only. Chat flavour (`lib/markdown.ts`): bold, italic, strike (two tildes only), inline code, fenced code, "> " quotes, lists and task lists, tables, headings drawn at text size (h1 18 px, others 15-16 px bold); left out so chat text stays as typed: indented code, setext headings, link definitions, quotes without a space (">.<"), a single asterisk inside a word ("2*3*4"), and the shrug keeps its backslash. Mentions (`<@id>` and old "@Name") are a tokenizer extension, so they never count inside code. Parsed once per text and member list (`markup.ts` cache); quotes and link previews read the same tree. No server change: rendering happens after decryption |
| 2026-09-23 | Audit log (migration 0018, docs/audit.md): every state-changing request records who did what to whom, where, from which IP address, in `audit_log`, metadata only (never message text, ciphertext, secrets, invite codes, file contents or names). Names are copied at the time so entries survive renames and deletions. Written in the request after the action succeeded (one indexed row; a failed insert is logged, the request still succeeds), not by a buffered writer that could lose entries on shutdown. Kept `PALAVER_AUDIT_DAYS` (default 14, the privacy policy's promise), pruned hourly. Admins page through it newest first by ID in the server dialog's "Audit" tab, filtered by action and actor. Posting, editing and reacting to messages, reads and rejected requests are not recorded |
| 2026-09-23 | Layout: the left column is the navigation landmark (`nav`) and folds to a 56 px rail (server, the call's mute/deafen/leave, own account, a dot for unread messages). Navigation, member list and the voice channel's chat have grips (`ui/Splitter.svelte`: drag, arrow keys, Home/End, Enter or double click for the default; a slider to assistive technology); widths and the fold are kept in the settings (`layout`), bounded when read. The stage keeps room for its call bar and the chat gives way first; too narrow for both, the chat goes below the stage. The voice channel's chat header shows icons (lock, megaphone) instead of words. Notifications show messages without their Markdown marks |
| 2026-09-23 | Screen share sound on Linux: the sound of exactly one program goes along, never the call. venmic (Vencord's PipeWire patchbay, MPL-2.0, prebuilt N-API binaries, optional dependency for Linux only) links that process's output streams into a virtual microphone (`vencord-screen-share`), included by `application.process.id`; Palaver's own processes and any Palaver by name or binary are excluded and refused (`client/src/main/appaudio.ts`). The renderer records that microphone without voice processing and publishes it as `ScreenShareAudio`. The share dialog offers no sound, the sound of the chosen window (its `_NET_WM_PID` via xprop) or a program from those playing sound right now. The virtual microphone is left out of the audio settings. cmake-js (only used to compile venmic where no binary fits) is overridden to 8.x for a fixed tar. macOS stays without sound (#47) |
| 2026-09-23 | Sounds get their own settings tab (Klänge): the switch, the volume, and each event with a switch and a play button; events without an uploaded sound are shown greyed out. The events a user switched off are kept in the settings (`mutedSounds`). New event `share-leave` for leaving a voice channel while sharing, instead of `voice-leave` and `share-stop` at once; others hear only `member-leave`. The settings dialog is wide now for its six tabs; its screen-sharing tab offers the program's sound on Linux like the share dialog |
| 2026-09-23 | Goodbye sound: the event `terminated` plays when the desktop app quits (Ctrl+Q, tray, shutdown, SIGTERM). The main process holds the quit, asks the renderer to play it and waits until it has ended, 4.5 s at most (sounds are at most 4 s); now 6 s (`farewellWaitMs`), alongside the wait for the session save; without an uploaded sound, with sounds off or the event switched off, it quits at once |
| 2026-09-24 | The Android app's application ID and Kotlin package are `de.iguild.palaver` (was `de.incudex.palaver`); Android sees it as a new app, so the old one is uninstalled and the account signed in again. Signing keeps the `palaver*` properties |
| 2026-09-24 | Away: admins choose an AFK voice channel and 15–60 minutes (migration 0019, server dialog tab Abwesenheit). The desktop app moves its call there after that long without input anywhere on the machine, or at once when the screen locks (Chromium's lock state, on Linux also the screen savers' D-Bus GetActive: Cinnamon, GNOME, MATE, freedesktop) or the machine sleeps; web and Android do not, as they only see their own page. Independently, palaverd disconnects anyone from voice after 60 minutes without input (fixed, `voiceTimeout`): the desktop app reports its idle seconds with every presence report, joining voice counts as input, and the client is told why (`voice_timeout`) |
| 2026-09-24 | Names in the voice channels of the sidebar open the member's menu (click, right click, menu key): profile, direct message, copy name, and "Für mich stummschalten" (this device does not receive their microphone; kept in the settings, `mutedUsers`). Admins and moderators of the channel get a red submenu Moderation: move to another voice channel (`POST …/voice/{uid}/move`, the member's client joins it on `voice_move`), mute for everyone, disconnect, and for admins ban (asks first in the member dialog). The context menu gained submenus (hover, click or arrow right; arrow left or Escape closes only the submenu) |
| 2026-09-24 | Away also means sound and microphone both off in a call, unchanged: that time counts like time without input (the longer of the two) for the AFK channel and for the server's voice timeout, on every platform, since it is known everywhere; web and Android report it while in a call, and a device that reports no idle time makes the server forget its earlier one |
| 2026-09-24 | Packaging: electron-builder no longer rebuilds native modules (`npmRebuild: false`): uiohook-napi and venmic ship N-API prebuilds, which work with any Electron, and a rebuild cannot cross platforms. The Windows package leaves out the locally compiled `uiohook-napi/build/` (node-gyp-build would take it before the win32 prebuild) and venmic (Linux only). The Windows installer can be built on Linux with wine (`npm run dist:win`) |
| 2026-09-24 | The desktop app's ID is `de.iguild.palaver` too (electron-builder `appId`: macOS bundle ID, Windows installer; the Windows AppUserModelID for notifications). macOS and Windows treat it as a new app for notification permissions; settings and the session stay, as Electron keys its data folder by the product name |
| 2026-09-24 | Event sounds play through one AudioContext that keeps running, decoded ahead into AudioBuffers (#64): a new `<audio>` element per sound opened a new output stream, and a suspended output device lost the first half second while waking up. Android keeps an `<audio>` element per sound: joining a call reroutes the output (communication mode), and a Web Audio stream in the WebView does not survive that. |
| 2026-09-24 | The AFK channel has no audio (#67): nobody speaks, shares or hears there, admins included, whatever its overrides grant. palaverd enforces it in LiveKit (`voiceRights`: join token and `UpdateParticipant` without publishing and without subscribing; the voice watcher also flips hearing when a channel becomes the AFK channel or stops being it), and the channel list leaves `speak` and `screen_share` out there, so clients open no microphone; they also disable the sound toggle and say why |
| 2026-09-24 | Event sounds never overlap a change of the microphone (#64): opening or closing it makes Chromium reopen its output streams (mixed for echo cancellation while the microphone is open), and an HDMI output or a phone rerouting to communication mode lost the sound's start. So `voice-join` plays to its end before the microphone opens, `voice-leave` (and `terminated` on quitting or signing out) before the call is disconnected; leaving is instant for the user (microphone silent, others inaudible, state reset), only the LiveKit disconnect waits |
| 2026-09-24 | Desktop: signing in, registering and unlocking happen in a window as small as the card (`Bridge.windowShape`, `lib/windowshape.ts`): fixed size, not maximizable, following the card as it grows; the card fills it without a frame of its own. Once signed in, the window gets the app's saved size back; the compact size is never saved as it. The window shows only once the renderer has said which shape (at most 5 s), so it does not jump. Dialogs there use the narrow layout (sheets). Web and phones are unchanged |
| 2026-09-24 | Settings follow the design system's SettingsDialog: from 640 px of the dialog's own width a vertical tab list beside the area, else a list whose rows open their area (back with the chevron, Escape, Android back); groups with condition badges (Desktop, Admins only, Android, Linux) that may be missing. Dialogs in general (Modal): a narrow window with a mouse keeps the dialog, filling the window with an 8 px margin; bottom sheets only on narrow touch screens (`sheetLayout`). Tabs wrap instead of scrolling sideways. Only Palaver's existing settings are in it; the canvas's sample content (autostart, font size, hardware acceleration, microphone volume …) is not |
| 2026-09-24 | Signing in, registering and unlocking follow the design system's Screen (canvas "Palaver – Einstellungen", sign-in boards): full screen, head with mark, title, "on <server>" and the settings gear; the server as a boxed row that opens "Change server" (checked with `/api/registration` before it counts; a dialog with a mouse, a sheet on touch); the password with show/hide; errors as a Notice at the top; the main action in the footer, above the keyboard; privacy policy and legal notice small and dimmed at the very bottom of the sign-in and registration screens, no copyright there. The desktop sign-in window is a fixed 400 × 640 (the Screen scrolls), no longer the card's size. Not built from the canvas: "stay signed in" (the session is always kept), recently used servers, the server's version in the row (not known before signing in) |
| 2026-09-24 | Screen sharing quality is two choices instead of presets: resolution Leicht (720p), Klar (1080p), Scharf (1440p) or Original (the screen's own, from `screen` × `devicePixelRatio`), and 15, 30 or 60 fps. Bitrate follows size and rate (0.05 bits per pixel at 30 fps, ×1.6 for twice the frames, at most 15 Mbit/s); the layers are 360p at half the rate and 540p or 720p at the full one. 15 fps sends with contentHint `detail` (text stays sharp), 30 and 60 with `motion` (Chromium keeps the frame rate under load, the 1080p30 share stuck at 20 fps with `detail`, #81). Stored presets map to the pair (`shareQuality` in settings.ts). Android offers 720p/1080p at 15/30 fps |
| 2026-09-25 | Direct messages allow attachments: `directPerms` grants `attach_files` alongside `send_messages` when the member's role has it. DMs predate attachments, and "attachments in every chat" had left them out. The composer on touch keeps a 13 px text inset when no button stands before the text |
| 2026-09-25 | Event sounds on the Linux and macOS desktop play through the system's player (`paplay`, `afplay`) as a stream of their own, started from the main process (`main/sounds.ts`): in the renderer they shared a few milliseconds of buffer with loading a server and setting up or ending a call, and came out choppy on Linux Mint. The renderer decodes them once and stores them as WAV with 0.1 s of silence before and 0.15 s after (a stream starting while a call connects lost its first 30 ms, measured). Web Audio stays for Windows, the web and as the fallback; Android keeps `<audio>` elements (docs/sounds.md, "Playback") |
| 2026-09-25 | A member's profile is no longer a dialog but the design system's ProfilePopover (canvas "Palaver – Profil"): a small non-modal card beside the name that was clicked (member list: left; author name in a chat, person in a voice channel, own name in the corner: right), on a narrow touch screen a BottomSheet. The trigger stays marked while it is open (`aria-expanded`); Escape, a click beside it or on the trigger close it, focus goes to its first action and back. Actions: own profile "Profil bearbeiten", others "Direktnachricht" and "Erwähnen"; moderation stays in the context menu, which no longer lists "Profil". A click on a person in a voice channel now opens the profile instead of the menu (right click and the menu key keep the menu) |
| 2026-09-25 | The waits around event sounds stay where the system's player plays them too: without them (the microphone opening during voice-join, the call ending during voice-leave) the sounds came out choppy again on Linux Mint with real hardware, while a null sink showed nothing; opening or closing the microphone reconfigures the audio graph for every stream |
| 2026-09-25 | Members have an own status line (`users.status_text`, migration 0022, at most 128 characters, one line; `PUT /api/me/status-text`), set in the profile dialog, shown in the profile card under the presence and as the member row's meta line when not in a voice channel (not while offline). Not encrypted, like the display name: part of the profile everyone on the server sees; not audited, like presence. The profile card shows the login name only on the own profile and to admins in the administration mode (the server sends it to admins and the account itself only) |
| 2026-09-25 | Screen shares default to the codec "Automatisch": AV1 where the sender's device encodes it in hardware (`MediaCapabilities.encodingInfo`, type webrtc, `powerEfficient`), else VP8 with simulcast; AV1 on the processor costs more than a game beside it can spare. Most users are on Windows 11 with graphics cards from the last years. A stored choice stays as it is (no migration: the accounts so far are Lars' own). H.264 was still excluded then (see the next entries) |
| 2026-09-25 | Screen shares can be H.264, and "Automatisch" takes it first where the graphics card encodes it: Palaver is for gamers, whose NVIDIA and AMD cards have encoded and decoded H.264 in hardware for a decade, so neither sender nor viewers spend processor time on it, and it sends three layers (simulcast) like VP8, while AV1 sends one (#77) and needs a newer card to decode. Order: H.264, AV1, then VP8. H.264 is no longer excluded: the licensing is a matter of numbers (Via LA, free up to 100,000 units a year), which Lars takes on; checked locally: LiveKit forwards it as `video/h264` with three layers |
| 2026-09-25 | "Automatisch" no longer asks MediaCapabilities: in Electron 44 `encodingInfo` (type webrtc) answers `powerEfficient: false` for every codec, also on a GeForce RTX 4060 Ti whose H.264 WebRTC encodes with NVIDIA's encoder, so it always fell back to VP8. The client now captures the screen first (`createScreenTracks`), sends a copy of it through a loopback between two peer connections for H.264 and AV1 at once, and reads `powerEfficientEncoder` from the first encoded frame (`sentCodec`, `lib/share.ts`; about 0.4 s); Chromium names the encoder only while the page captures, hence the real track. Measured on that card: H.264 in hardware, AV1 in `libaom` (processor) |
| 2026-09-25 | The quality selection is gone from the stream tile: it took room on every tile. The quality others' screens are received in is only the setting "Qualität beim Zuschauen", for all screens, and a change reaches running streams at once |
| 2026-09-25 | Stream statistics left the stream tiles, where they covered the picture. The setting (still `shareStats`, so stored choices stay) is now "Stream-Debugging" in a new settings area "Erweitert" and shows a panel above the call bar: one's own share as sent (also while the preview is not drawn), and each other screen as it arrives while played; the stage keeps room for the panel's measured height |
| 2026-09-25 | H.264 goes as High profile where the graphics card encodes it. LiveKit (1.13.7, measured locally) accepts Constrained Baseline (42e01f) and High (64001f) and answers the first of them the offer names; Chromium names Constrained Baseline first and encodes it with OpenH264 on the processor, on Windows also next to an NVIDIA card, which encodes Baseline, Main and High (all measured on a GeForce RTX 4060 Ti). The hardware check now tries High, and the publish offers it first (`preferH264High`, `lib/share.ts`: livekit-client has no option, so `RTCPeerConnection.addTransceiver` is wrapped during the publish for the captured track only). Measured against LiveKit: three layers 64001f, all NVIDIA's encoder. Chosen by hand, H.264 is High where the card encodes it, else Constrained Baseline in OpenH264 |
| 2026-09-26 | Forwarding takes the files along (#45): the server copies them into the target channel as the forwarder's uploads (`POST /api/channels/{id}/attachments/copy`: the file must be visible to the forwarder, the target needs `send_messages` and `attach_files`; audited as an upload with `copy_of`), so nothing is transferred twice. A voice channel's chat opens without joining: the message icon on its row shows it like a text channel; in the own call it opens the chat beside the stage |
| 2026-09-26 | Settings and server details are one dialog with grouped navigation (design system: "Gemeinsamer Dialog mit Gruppen"): Mein Palaver, Server, Verwaltung (admins in administration mode only). The line under the title follows the group of the open area; "Dieses Gerät" moved to Mein Palaver. The facts live in `lib/details.svelte.ts`; `ServerInfoDialog` is gone |
| 2026-09-26 | The head template "classic" ("Bisher") is gone from Serverdetails › Name und Bild; servers that used it show "calm" (Ruhig), the new default (migration 0026) |
| 2026-09-26 | Dogan by consent (#93): the server's owner (new: `server_profile.owner_id`, else the oldest admin; `palaverd owner`) is asked once after signing in; on yes palaverd registers itself without a code (`dogan/register/v1`, answered at `GET /api/dogan/challenge` only while registering), and switching off in the server details asks first and has Dogan delete everything (`dogan/deregister/v1`). Dogan's URL is built in, `PALAVER_DOGAN_URL=off` turns it off; `PALAVER_PUBLIC_URL` is optional (the owner's client names the address) |
| 2026-09-25 | palaverd reports to Dogan (#91), a separate service that watches several servers: enrollment with a one-time code, an Ed25519 key kept in the database, a signed heartbeat every minute with counts and health, never names or content. New: `PALAVER_PUBLIC_URL`, `PALAVER_DOGAN_URL`, `PALAVER_DOGAN_ENROLL` |
| 2026-09-27 | Game activity (#105), Linux desktop only for now: `client/src/main/games.ts` looks at the user's own processes in `/proc` — a Blizzard executable (Battle.net, usually under Wine), `SteamAppId` in the environment (named from the app's `appmanifest_*.acf` in any Steam library; tools such as Proton left out), or Lutris' `GAME_NAME` (with `LUTRIS_GAME_UUID`), in that order; launchers alone are no game. Off until the user turns it on (Einstellungen › Allgemein › Spielaktivität); only the name goes to the server, with every presence report (`activity`), kept per session in memory like the status and hidden while offline or invisible. The member row shows "Spielt …" before the status line. No Discord IPC and no Discord game list |
| 2026-09-28 | Several servers on one host can share one LiveKit (#113): `PALAVER_LIVEKIT_ROOM_PREFIX` goes in front of every room name (`<prefix>channel-<id>`), and a server only lists and moderates rooms with its own prefix. Empty keeps the old names, so existing servers are unaffected. LiveKit keys are not scoped to rooms: whoever reads one server's key could reach the other rooms, acceptable on a host with one operator |
| 2026-09-29 | Several Palaver servers on one host are a separate, closed product (`lasse-tech/palaver-hosting`); the servers stay identical to this repository's. Here: `PALAVER_LIVEKIT_ROOM_PREFIX` (above), `install.sh --cert <name>` for an existing (e.g. wildcard) certificate, a certbot that is not from apt is kept, `doctor` takes the command, unit and environment file for its hints from `PALAVER_CTL`, `PALAVER_UNIT`, `PALAVER_ENV_FILE` |
| 2026-09-29 | Sign-in, revised (#116, canvas "Palaver – Einstellungen", boards "Anmeldung, überarbeitet"): the desktop sign-in window is 480 × 740 instead of 400 × 640 and nothing in it scrolls. No group headings; the fields stand in the design system's `.pv-form`, pairs (username and display name, password and its repetition) in `.pv-fieldgrid`, side by side while each column gets 180 px, else one below the other (web, phone). Registering and recovering ask for the new password twice. A password that breaks a rule is named at its field (`Field` `error`), which is marked and focused; other errors stay a Notice at the top, scrolled into view. Passwords need 8 characters instead of 10. The legal links are the design system's `.pv-legal` |
| 2026-09-29 | The first server runs as an installation like any self-hosted server; its hand-built deploy directory is gone |
| 2026-09-30 | Minutes in a voice channel (#120): one shared Markdown document per voice channel, CodeMirror 6 on a Yjs text. Each person picks the view in the settings: **formatted** (rich text: no Markdown to be seen, the marks hidden and stepped over, a toolbar for bold, italic, strikethrough, two heading levels, bulleted, numbered and task lists, quote and code, Ctrl/⌘+B and +I) or **Markdown** source; both edit the same text, so people with either view write together, with each other's cursors. No underline: Markdown has none. Updates go out batched over REST (raw body, up to 1 MiB), are stored encrypted (`minutes_updates`, docs/e2ee.md) and pushed over the event socket, small ones with their ciphertext: the one place events carry content. Cursors go over the socket, unstored. Starting and writing need `speak`, ending needs to have started them or `moderate`; ending posts them to the channel's chat as a Markdown file (with hard line breaks, so the file reads line for line as the editor shows it) when the user may post files there |
| 2026-09-30 | The formatted minutes view takes the design system's FormatToolbar (canvas "Palaver – Protokoll im Sprachkanal"): a paragraph style menu (text, headings 1–3), bold, italic, code, link (link editor: address, text without a selection, remove, open; Ctrl/⌘+click opens a link), bulleted and numbered list, checklist, quote; compact when the row does not fit, docked above the phone keyboard; the design system's shortcuts (Ctrl/⌘+B, I, E, K; +Shift+0–3, 7, 8, 9). Strikethrough left the toolbar; tables stay Markdown source in the formatted view. Markdown on a touch screen gets the design system's keys (# - [ ] **). The toolbar reaches the lazily loaded editor through a small control (`lib/minutes-control.svelte.ts`), so CodeMirror stays out of the main bundle |
| 2026-09-30 | Minutes templates per voice channel (#120): up to 20, name and Markdown encrypted with the channel key (`minutes_templates`, label `palaver/minutes-template/v1`); kept in the channel's settings by whoever has `manage_channels` (routes behind `authed(perm.ManageChannels)` and `managedChannel`), offered by "Start minutes" before the built-in "Vorstandssitzung" and "Leer". `{datum}`/`{date}` and `{uhrzeit}`/`{time}` become the start's date and time |
| 2026-09-30 | Minutes export "Copy as MediaWiki text" (`lib/minutes-wiki.ts`, loaded on demand): the same Markdown parser as the editor (GFM) turns the minutes into MediaWiki markup, for pasting into a wiki: headings `= … =`, `'''bold'''`, `''italic''`, `<s>`, `<code>`, `[url text]`, `*`/`#` lists (nested; tasks as ☐/☑), `<blockquote>`, `<pre>`, `{| class="wikitable"`, `----`. Every line stands on its own, as in the editor (`<br />`). Text goes over unchanged, so wiki markup typed into the minutes keeps working in the wiki |
| 2026-09-30 | Theme "Büro"/"Office" from the design system, for formal meetings: cool greys and navy, smaller radii, the sans face for display type, hairline frames around tiles and the call bar; a light theme to the OS (Electron `themeSource`, Android system bars). System never picks it, like Neon. With five choices the theme switch is a select (Dunkel, Hell, Büro, Neon, System); Ctrl/⌘+Shift+L goes from Büro or Neon back to Dunkel |
| 2026-09-30 | Büro changes more than colour: the design system's theme layer (`--pv-*` in components.css) carries font families, the type ramp, the bold weight, overline casing, radii, control, row and avatar sizes; Büro sets them from the `-office` tokens (Noto Sans and Noto Sans Mono, bundled like the other faces, body 14/20, 32 px controls, 28 px rows). Client styles read only the layer, never `--font-*`, `--radius-*` or `--size-*`; touch sizes stay the same in every theme |
| 2026-09-30 | Sign-up asks for the display name first and proposes a free username from it (`POST /api/register/username`: "Jürgen Weiß" → juergen.weiss, derived at once in the client by the same rule); `POST /api/register/check` runs the server's checks before any keys are made, so no backup keys exist for an account that is then refused (#124, #126, #127). The sign-in fields stand one below the other again, and the sign-in screen is one type step smaller than the design system's forms (touch keeps its sizes) |
| 2026-09-30 | The sidebar shows unread messages as count badges (`pv-badge--count`, "99+" from 100; palaverd's `unread_count` counts others' messages after the read marker up to there) instead of a pip |
| 2026-10-05 | Palaver is public and ships no installation scripts: `install.sh`, `uninstall.sh`, `palaverctl`, the server bundle and `make deploy` are gone. INSTALL.md lists every command and configuration file; `palaverd -env FILE` loads the environment file itself (the real environment wins), so `sudo -u palaver palaverd -env … doctor` replaces `palaverctl`. The website page palaver.social/install-server.html is generated from INSTALL.md in `lasse-tech/lasse-web` |
| 2026-10-07 | The website palaver.social (landing page, FAQ, outposts, server guides) moves from `lasse-tech/lasse-web` into its own repository `lasse-tech/palaver-social`; its pages sit at the root instead of being rewritten from www.lasse-tech.de/palaver/, which redirects there. INSTALL.md and UPDATE.md stay here, they change with the server; the German translations and the generator live there |
| 2026-10-10 | The server comes as the Debian package `palaver-server` (#148) from Palaver's own apt repository `https://palaver.social/apt/` (suite `stable`, component `main`, amd64, signed by a key of the release runner), together with the client package `palaver`; every release tag without a suffix goes there, older versions stay in the pool. The package carries palaverd, the web client, the units `palaverd.service` and `palaverd@.service` (`/usr/lib/systemd/system`) and, as conffiles, the nginx snippet `palaver-web.conf` (its CSP names the site by `$host`, so it holds no per-server value), logrotate and the journal namespace; its maintainer scripts only create the user `palaver` and the directories `/opt/palaver/etc` and `/var/log/nginx/palaver` if missing, reload systemd, restart running servers on upgrade and stop them on removal. Database, `palaverd.env`, LiveKit, nginx site and certificate stay manual steps in INSTALL.md. The binaries are public before 1.0 there; GitHub still gets none |
| 2026-10-11 | Pre-releases go into the apt repository too (#150): two suites share its pool, `stable` (releases, production hosts) and `testing` (releases and pre-releases, the release test's test server); `apt-repo.sh` derives membership from the Debian version, which is the tag's version with `~` for `-` in both packages (`0.3.2-rc.1` → `0.3.2~rc.1`, sorting before `0.3.2`; electron-builder does this for the client, `build-server-deb.sh` the same for the server). The release test installs from `testing` with apt instead of build-server files; build-server stays for ad-hoc builds outside the repository. |
| 2026-10-21 | Guests (#170): an admin's guest invite (`guest_invites`, migration 0035) admits people without an account to one voice channel, as a link `https://<server>/#guest=<code>` (the code stays in the fragment, nginx never logs it). The web client alone takes them in (`lib/guest.ts`, `components/GuestApp`): a name, then the call; the guest token lives in `sessionStorage`. A guest session (`guest_sessions`) is no row in `users`, so `ChannelViewers` never counts a guest and no channel key is ever sealed to one: voice only, no text, no member list. Kept apart from invites so a guest code can never register an account, and from `sessions` so a guest token never passes `authed()`. Rights and expiry come from the invite (`speak`, `screen_share`). LiveKit identity `guest-<id>` (`voice.Who`), never a number; the voice watcher removes guests whose session ended or belongs to another channel, and guests have no idle timeout. Members' clients list guests from `GET /api/guests` with a guest badge; moderators mute or kick them, and kicking ends the session. Considered: guests with text via a throwaway end-to-end identity; rejected for now (Lars: voice only) |
| 2026-10-22 | Others' screens never pause in the background: a viewer who pressed play watches while playing (Lars). Revises 2026-09-23; the setting "Streams auch im Hintergrund weiterlaufen lassen" and the per-stream eye toggle are gone. Only the own preview still pauses without focus (`previewInBackground`), and keeps its last frame as the still, not the first |
| 2026-10-24 | Revocation closes the side doors (#172, security audit): an invite and a guest invite carry their creator's authority. They redeem only while the creator is an admitted, unbanned admin (`created_by` NULL: `palaverd invite`), and go when the creator is banned, demoted or deleted (migration 0036: `ON DELETE CASCADE`, `dropOrphanInvites`). Admins list and revoke open invites in the invite dialog (`GET`/`DELETE /api/invites`, `/api/guest-invites`); codes are never listed. Kicking a guest uses up the invite that admitted them (`guest_sessions.invite_id`); other guests of that link stay, revoking the link ends them all. A device link is claimed only while the approving session lives, so logout, password change, recovery and ban void unclaimed links; the phone-code dialog drops its codes on renewal and close. Password change and recovery also end the account's calls (LiveKit knows no sessions, so a call on the changing device ends too). The event hub counts Refresh calls per connection and judges events against permissions that caught up, dropping channel events while a reload fails |
| 2026-11-01 | Direct messages to oneself (like Slack's own channel, to pass something from one device to another): a direct-message channel with `user_a = user_b` (migration 0039 relaxes the check to `<=`; the pair index keeps it to one per account). `OpenDirect` accepts the own id; the picker lists the user first, the member menu offers "Direct message" on oneself too, and the client names it "Name (you)". Viewer and key handling need nothing new: the only viewer is the user, and a channel key sealed to the own identity is trusted. Own messages do not notify. Unread works per device there: the account's read marker moves as soon as the sending device shows the message, so the client keeps this device's marker in localStorage (`lib/self-read.ts`, per server and channel; a device seeing the conversation for the first time starts at its newest message) and counts the messages after it itself, since the server counts only others' messages |
| 2026-11-01 | The Windows installer of a release is built natively on a Windows machine (`Makefile.bat build-windows`) instead of with wine on the release runner: Forgejo's runner is supported on Linux only, so the release job on the Linux runner sends the tagged tree there over SSH (`git archive`, no git needed on Windows), builds it while the Linux builds run, and copies the installer back before it publishes; one release, one SHA256SUMS. The job waits a few minutes for the build host and fails otherwise. The release command waits for the job and returns once every file is published. `make build-windows` with wine stays for local builds |
| 2026-11-07 | Sessions slide: `SessionLifetime` (30 days) counts from the last use, not from the sign-in. `authed()` and the events sign-in renew a session through `sessionUser`, at most once a day (`sessionRenewal`, a conditional `UPDATE` that never shortens or revives one). Before, every sign-in ended 30 days after the login, and servers signed in on the same evening all dropped out together. The desktop client keeps a `session.json` it cannot decrypt as `session.json.unreadable` instead of deleting it |
| 2026-12-18 | Consent at sign-up: `PALAVER_PRIVACY_URL` makes every sign-up accept the server's privacy policy (GDPR Art. 7 and 9, needed where membership alone says something about a person). palaverd refuses without it (`privacy_not_accepted`), so a client cannot skip it; time and address are stored on the account (migration 0040), not only in the audit log, which is pruned. Off by default. Guests by invite link have no account and are not asked |
| 2026-12-20 | Video in voice channels (Lars): a camera button in the call instead of calls of their own; one-to-one calls from direct messages with ringing are left for later. Own permission `camera` (bit 9, migration 0041: given to every role, and overrides changed, like `screen_share`; guests per invite), since a server may want voices and screens but no faces. Muting a member leaves the camera alone; moderators disconnect instead. Like voice and screens, video is encrypted in transit, not end to end: LiveKit forwards it |
| 2026-12-23 | LiveKit comes as the Debian package `palaver-livekit` from Palaver's apt repository: LiveKit's unmodified release binary, pinned by checksum, and `livekit.service`. Installed by hand, 1.13.7 stayed on servers after 1.14.0 had closed a remote crash; now `apt upgrade` brings the fix. A package of its own instead of part of `palaver-server`, so that calls drop only when LiveKit changes, not on every palaverd update. `palaver-server` recommends it, which also moves servers with a hand-installed LiveKit (same path; their unit in `/etc` wins until removed, UPDATE.md). `livekit.yaml` stays by hand. Revises 2026-10-10 |
| 2026-12-23 | Storage and write limits (#182, Lars). Files: 1 GiB per member, admins included, and 10 GiB per server, both configurable; the server limit is the one that protects the disk, since the per-member one grows with the members. palaverd cannot see the database's free disk space, so the operator sets the value. Checked under an advisory lock in the inserting transaction, so parallel uploads cannot overrun it; forwarding counts as a copy. At the limit uploads fail, nothing is deleted. Writes: fixed token buckets per account (`guards.go`): messages 30 then one per 3 s (the bot posts at most 16 parts at once), reactions 60 then one per second, calls, display name and status line 5 then one per minute. Without a limit: presence (merged for others), minutes and key exchange, where a refusal would break editing or encryption |
| 2026-12-23 | Hardening (#182). **Kick**: `Remove` revokes the join tokens (`RevokeTokenTs` = now + 1 s), LiveKit's own refreshed ones included; it needs `token_revocation`, off by default in LiveKit 1.14, so `livekit.service` turns it on by environment variable: `livekit.yaml` is the operator's, and older LiveKit ignores the variable. The list is in LiveKit's memory. A kicked member who may still connect gets a new token and can rejoin; a ban or a denied `connect` keeps them out. **IPv6**: every per-address limit counts the /64 and, four times as large, the /48 a customer may hold. **Units**: no capabilities, system call filter, no namespaces, foreign processes hidden, `MemoryMax=50%` (a share, not a size, so that it fits any host; palaverd peaks near 100 MB). **Names that look alike** (`api/lookalike.go`, after Unicode TR 39 and 31): one script, or Latin plus one that has no letters drawn like Latin ones; Cyrillic, Greek and Armenian do not mix with Latin, scripts out of everyday use are refused. A new name also must not look like an existing one (`Iars`, `0tto`, full width, all-Cyrillic `Соса`). Names from before stay |
