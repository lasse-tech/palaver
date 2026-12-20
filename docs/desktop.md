# Desktop app internals

Why the Electron main process (`client/src/main/`) and the client build do
what they do. The overview is in docs/architecture.md, "Client"; event
sounds are in docs/sounds.md.

## Session storage (`session.ts`, `main.ts`)

- **Asynchronous safeStorage only** (`keyringAvailable`): the synchronous
  API blocks the whole main process on Linux when no Secret Service answers
  on D-Bus, until the call times out after about 25 s (#5). The keyring is
  probed once right after start-up, so a login rarely waits for it.
- **Chromium's built-in key counts as no encryption** (`builtInKey`). On
  Linux, Chromium marks ciphertext made with a keyring key `v11` and falls
  back to a built-in key (`v10`) when no keyring answers, while still
  reporting encryption as available. That protects nothing, so such a
  session is stored as plain text (in a file only the user can read), and
  loading it never waits for a keyring. On macOS and Windows `v10` means a
  Keychain or DPAPI key and is fine.
- A session is stored anew when the keyring rotated its key
  (`shouldReEncrypt`), or to replace a file an older version encrypted with
  the built-in key or wrote without the identity field.
- Every save and clear bumps a counter, so a slow save cannot outlive a
  logout.
- **Quitting waits for pending saves** (#14, `before-quit`, up to
  `quitWaitMs` = 30 s): asking the keyring can take many seconds, and
  quitting meanwhile would lose the unlocked identity, so the next start
  would ask for the password again. The goodbye sound plays meanwhile.

## Window and lifecycle (`main.ts`)

- `backgroundThrottling: false`: Palaver usually runs minimized next to a
  game; voice and the presence heartbeat must not be throttled.
- The window stays hidden until the renderer says which shape it wants
  (sign-in card or app size, `Bridge.windowShape`), at most `shapeWaitMs`
  (5 s), so it does not jump.
- **Notifications**: the permission handler must allow `notifications`,
  or Electron drops every notification silently although
  `Notification.permission` says "granted". Windows shows an app's
  notifications only under its AppUserModelID (the one the installer gives
  the Start menu shortcut, `build.appId`); a Store package has its own from
  the package identity, and setting another one would cut its notifications
  off, so it is set only outside the Store.
- Logging out, shutting down or a signal end Palaver instead of hiding it to
  the tray; otherwise the session manager sees a refused close and stops
  the logout.
- Relaunching releases the single-instance lock first: the new process
  would otherwise find it still held, take itself for a second start and
  exit at once.
- macOS needs an application menu for Cmd+Q, copy/paste and window
  handling; elsewhere there is none.
- **Screen sources** are cached from the listing, because on Wayland every
  listing opens the system picker again. Chromium names whole screens in
  English ("Entire screen"), so the renderer names them in the UI language.
  System audio (`loopback`) exists only on Windows and is requested only
  when the user asked to send sound along.
- TLS certificates are recorded while Chromium verifies them (for the server
  details); the verification result itself is left alone.
- The file picker returns files over the size limit without content, so the
  renderer can name the one that is too large without reading it.

## Tray (`tray.ts`)

Lessons taken from Duktus, unseen and kreisel:

- A tray may not exist (GNOME without the AppIndicator extension). Closing
  hides to the tray only where something owns
  `org.kde.StatusNotifierWatcher` (`hasTrayHost`), or the window could never
  come back. Windows and macOS always have one.
- The tray object stays referenced and is destroyed on quit (`destroyTray`),
  or Windows keeps a ghost icon.
- Replacing the menu while it is open has crashed GTK menus: it is rebuilt
  only when its content changed.
- The menu may fail to show (drawn by the panel): Ctrl+Q quits from the
  window too.
- On X11 (GTK) a hidden window reports its place higher by its title bar,
  and `show()` puts it there, a bit higher each time until it hits the top
  edge. `toTray` keeps the place the window manager gave it and
  `showWindow` restores it while still hidden, so it maps there without a
  jump. X11 window managers may refuse focus to a window that asks for it
  (focus-stealing prevention); raising it on top once brings it forward.
- Without a window (macOS keeps the app running) the menu shrinks to open
  and quit: there is no renderer, so status and call clicks would go
  nowhere, and badge and unread dot would show state nothing keeps up to
  date.

## Updates (`update.ts`)

Palaver keeps running in the tray and a second start only brings its window
back, so a build installed over the running one would never be used.
`watchForUpdate` checks the installed file every minute (size and mtime);
once it changed, the window offers a restart. Store installs are left to the
Store.

- **Finding the AppImage** (`appImage`): the AppImage runtime does not
  always set `$APPIMAGE` (electron-builder's does not). Then the mount the
  executable lives in names the image file in `/proc/self/mountinfo`
  (`fuse.<file name>`), and the runtime process serving that mount runs the
  image file itself (`/proc/<pid>/exe`). The AppImage is what gets
  replaced; its mount goes away with the process.
- **Restarting an AppImage** (`relaunchInstalled`): Electron's relauncher
  runs from the mounted image, which is unmounted when this process ends, so
  it never starts the new one. A detached shell outside the image waits a
  second and starts the AppImage file. First it closes every descriptor it
  inherited beyond stdin/stdout/stderr: Chromium leaves many open across
  exec (sockets, pipes, files in the old image), which would keep the old
  image mounted and its sockets alive. It needs bash, because dash cannot
  name descriptors above 9; the loop's stderr is not redirected, which would
  park it on a descriptor the loop then closes.

## Push-to-talk (`ptt.ts`, `portalptt.ts`)

- Electron's `globalShortcut` reports presses, never releases, which
  push-to-talk needs: a global keyboard and mouse hook (`uiohook-napi`)
  instead. macOS asks for the accessibility permission once.
- Wayland allows no global hooks. A keyboard key goes through the XDG
  GlobalShortcuts portal (KDE Plasma 6, GNOME 48+); the desktop asks the
  user once to confirm, and the key can be changed in its settings later.
  The portal knows no mouse buttons.
- Each key gets its own shortcut id, so choosing another key in Palaver
  offers that key to the desktop instead of reusing the old binding.
  Closing the portal session does not make the desktop forget the binding.
- Host (non-Flatpak) apps register with the portal's registry before any
  other call (portal 1.19+); older portals guess the app from the process.
  Portals before 0.9 chose the request object path themselves.
- Where neither works (a mouse button on Wayland, no portal, macOS without
  the permission) the renderer listens itself, while Palaver has the focus.

## Linux integration

- **Screen lock** (`lock.ts`): `getSystemIdleState` knows it on macOS and
  Windows; on Linux Chromium misses desktops whose screen saver speaks only
  its own D-Bus interface (Cinnamon: `org.cinnamon.ScreenSaver`), so the
  common ones are asked for `GetActive()`.
- **D-Bus** (`dbus.ts`): one connection per bus, because portal sessions
  belong to the connection that opened them. Big-endian messages are
  dropped (no such sender on x86 or ARM desktops).
- **Program sound in a screen share** (`appaudio.ts`): venmic links the
  output streams of exactly one process (by `application.process.id`) into
  the virtual microphone `vencord-screen-share`. Any Palaver process, also
  another instance or account on the machine, is never linked: its sound is
  a call's voices, which must never go out with a stream. Only programs,
  never a microphone or capture device. A new patchbay learns PipeWire's
  nodes shortly after it is made, so listing waits for that. The shared
  window's process comes from `_NET_WM_PID` (X11 only; null on Wayland).
- **Game activity** (`games.ts`): read locally from the user's own
  processes in `/proc`; only the game's name leaves the module. Blizzard
  executables come first, because games started from Battle.net inside
  Lutris carry Lutris' `GAME_NAME` "Battle.net"; a launcher alone counts as
  no game, Steam tools (Proton, runtimes) are left out. Names are cut to 128
  UTF-16 units without a half surrogate pair at the end.

## Link previews (`preview.ts`)

Fetched on the sender's device so that neither the server nor the readers
of a message contact the site. Only public http(s) addresses: a preview
must not carry the title of a router or intranet page into a chat. Redirects
are followed by hand and every target is checked again; size (512 KiB of
page, the head is enough) and time are capped, and no cookies are sent. The
Android app does the same in `LinkFetcher.kt`; the web client cannot fetch
other sites and builds no previews.

## Build (`client/vite.config.ts`, `client/scripts/`)

- Warnings are errors, with one exception: Rolldown's `PLUGIN_TIMINGS`
  check is off (Lars, 2026-09-25). It warns when plugins take much of the
  build time, which depends on the machine, not the code: on slower
  computers (the "ubuntu" machine) Svelte's compile step alone takes over a
  second, and the build failed with nothing to fix. Every other Rolldown
  warning stays an error (also in `vite.web.config.ts`).
- `chunkSizeWarningLimit` was raised from the default 500 kB with Lars'
  approval (2026-09-23): `livekit-client` is a single 556 kB ES module that
  cannot be split and is already lazy-loaded on the first voice join. The
  default targets pages downloaded over the network, while the app loads
  from local disk. The proper fix would be a smaller LiveKit build, which
  upstream does not offer. Keep the limit tight so other growth still fails.
- `vite-emoji.ts` trims emojibase's data to what the picker reads (no skin
  tone variants, hexcodes or component group), which halves the lazily
  loaded chunk and keeps it under the limit.
- `scripts/build-main.js`: the preload script is CJS, as sandboxed preloads
  require; native modules (push-to-talk hook, venmic) stay in
  `node_modules` and load at run time. Any esbuild warning fails the build.
- Font licence texts (OFL-1.1) travel with the font files in every build
  (desktop, Android, web); the web build also ships the MIT licence of
  `@noble/hashes`.
- `scripts/check-scrypt.js` (`make test`): the web client's scrypt
  (`@noble/hashes`) and Node's `crypto.scrypt` must give the same bytes, or
  an account made on one cannot sign in on the other. The password is
  deliberately not in NFKC, so the normalization is checked too.
- `client/src/web/main.ts` imports the renderer dynamically after the
  bridge: shared chunks are evaluated before static imports, and some
  renderer modules read `window.palaver` at load time.
