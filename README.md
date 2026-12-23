# Palaver

A private voice, video, text and screen-share chat for gamers — in the spirit of
Discord and TeamSpeak, but self-hosted and invite-only. The point is to show
that a group does not have to depend on either, and to share what we learn
along the way.

- **Server:** Go app server (`server/`) for accounts, roles, channels and text,
  plus [LiveKit](https://livekit.io) as the media server for voice, video
  and screen sharing.
- **Client:** Electron app for Linux, macOS and Windows (`client/`), in German and
  English (system language by default), with dark, light, office, neon and system
  themes from the Palaver design system (system never picks office or neon). A tray icon (menu bar on macOS) shows the own status
  as a badge and offers status, mute, deafen, leave and quit; closing the
  window keeps Palaver running there (Linux: only where the desktop shows tray
  icons). Ctrl+Q quits. New messages bring a system notification (mentions and
  direct messages, all messages, or none; not while on do not disturb); a
  click opens the channel, and until it is read the tray icon carries a dot. Cameras in voice channels: everyone who turns theirs on is seen by the
  whole channel. Audio and camera settings: microphone, output device and camera,
  echo and noise suppression, and push-to-talk on any key or side mouse
  button, working while a game is in front (a global hook via
  `uiohook-napi`; on Wayland a key through the desktop's GlobalShortcuts
  portal (KDE Plasma 6, GNOME 48+), which asks once to confirm it; a mouse
  button there, and in the browser, only while Palaver has the focus; macOS
  asks for the accessibility permission). Admins upload short sounds for
  events (joining and leaving voice, others coming and going, mute, deafen,
  push to talk, screen shares, messages, connection lost and back) in the
  server dialog; each user can turn them off or set their volume
  ([docs/sounds.md](docs/sounds.md)).
- **Android:** the same UI in a WebView app (`android/`, Kotlin): sign-in
  and registration with end-to-end keys, text channels, member list, voice
  (also in the background, with a call notification), camera, screen sharing,
  message notifications while the app runs.
- **Xbox (Series X|S):** the same UI in a WebView2 app (`xbox/`, C#, UWP), read,
  watch and chat on the TV with the controller. Foreground only, and the console
  shares no screen of its own — it receives them. Built on Windows
  (`Makefile.bat build-xbox`) and shipped through the Microsoft Store under the
  same package identity as the desktop build.

![Voice channel, light theme](docs/screenshots/voice-light.png)

See [docs/architecture.md](docs/architecture.md) for the design.

## Building

Server: Go (see `server/go.mod`), `golangci-lint` v2 and PostgreSQL.
Client: Node.js 22.12 or later (the packaging tools load ES modules with `require`).

`make install` builds the client only, on every platform. On **macOS** it copies `Palaver.app`
to `~/Applications` (`make uninstall` removes it); on first use macOS asks for the
microphone, and screen sharing needs *System Settings → Privacy & Security →
Screen Recording* (restart Palaver after granting it).

The macOS app is signed with a Developer ID certificate and runs under the hardened runtime
(`client/resources/entitlements.mac.plist`). `make dist-mac` builds a DMG for other Macs: signed,
notarized and stapled. It submits with a notarytool keychain profile named by
`MAC_NOTARY_PROFILE` (default `palaver`), stored once with an App Store Connect API key:

```
xcrun notarytool store-credentials palaver --key ~/.appstoreconnect/private_keys/AuthKey_KEYID.p8 --key-id KEYID --issuer ISSUER-UUID
```

Without a Developer ID certificate, `npm run dist:mac-adhoc` in `client/` builds an ad-hoc signed
app instead; it runs on the Mac that built it.

On **Linux**, the AppImage needs libfuse 2. Arch and CachyOS do not install
it by default: `sudo pacman -S fuse2` (`make install` points it out).

On **Linux with X11**, Chromium captures a shared screen by copying every
frame on the CPU: a whole 4K screen arrives at about 20 fps whatever the
chosen quality. Sharing the game's window at the size sent (e.g. 1920×1080)
reaches 60 fps (#72). Windows captures through the GPU and is not affected.

On **Windows**, `Makefile.bat` has the same targets for the client
(`Makefile.bat build-windows` builds the installer `client\release\Palaver Setup *.exe`,
`Makefile.bat install` builds it and installs Palaver for the current user,
`Makefile.bat uninstall` removes it; `lint` runs the client linters, server and
Android lint run on Linux).

**Smart App Control** (on by default on freshly installed Windows 11) blocks the
unsigned `Palaver.exe` of `debug` and `install` and the setup, and the
test-signed AppX too: it only lets unknown programs run that carry a signature
from a CA Microsoft trusts (#78). For development, `Makefile.bat client-run`
builds the client and starts it from source with the stock `electron.exe` from
npm, which Smart App Control knows. Releases need the Store or a real signature.

The **Microsoft Store** package (MSIX/AppX, identity `1886lassetech.Palaver`)
can only be built on Windows; electron-builder refuses AppX on Linux:

| `Makefile.bat …` | What it does |
|---|---|
| `build-appx` | unsigned `client\release\Palaver *.appx` to upload in Partner Center, which signs it |
| `install-appx` | the same package signed with a local test certificate (created once in `build\`, trusted in `LocalMachine\TrustedPeople`, asks for administrator rights once) and installed, to test it as the Store ships it |
| `uninstall-appx` | removes the package again |

The tiles come from `client/resources/appx/` (`make appx-assets` renders them
from the Palaver mark). In a Store install Palaver takes its notification ID
from the package and leaves updates to the Store.

| Target | Purpose |
|---|---|
| `make help` | every target and variable with a short description |
| `make debug` | debug builds: `build/debug/palaverd` and the unpacked app in `client/release/` |
| `make install` | client only, release build: Linux: the AppImage with launcher and icon to `$PREFIX` (default `~/.local`); macOS: `Palaver.app` to `~/Applications`. The server is not built; it is installed by hand ([INSTALL.md](INSTALL.md)) |
| `make uninstall` | remove what `make install` put in place |
| `make deploy` | prints where the server guides are; servers are installed by hand (`INSTALL.md`, `UPDATE.md`) |
| `make lint` | lint (server, client, Android); must pass with zero issues |
| `make test` | unit tests (server, Android) and the web client's scrypt against Node's |
| `make web` | web client into `client/dist/web/` (`npm run build:web`) |
| `make build-windows` | Windows installer (`client/release/Palaver Setup *.exe`), built on Linux with wine: GE-Proton from Steam's `compatibilitytools.d` (newest), else the system's wine; `WINE_BIN=<dir>` picks another |
| `make debug-android` | Android debug build, installed on the connected device (`ANDROID_SERIAL` picks one) |
| `make release-android` | signed release APK `android/app/build/outputs/apk/release/de.iguild.palaver-<version>-release.apk`; stops when the signing properties are missing |
| `make apk-android` | the signed release APK copied to `$OUT/apk/de.iguild.palaver-<version>.apk`; `OUT` is `out/` by default |
| `make install-android` / `make uninstall-android` | signed release build on the device / remove the app (release and debug) |
| `Makefile.bat build-xbox` | Xbox package for Dev Mode sideloading (`xbox\bin\package`), built on Windows with Visual Studio 2026 (UWP tools, C++ for Native AOT) |
| `Makefile.bat package-xbox` | Xbox Store package (`.msixupload`) for Partner Center |
| `make dev-db` | create the local development database |
| `make run` | run a debug build against the development database |
| `make clean` / `make distclean` | remove build output / also dependencies |

### Android

Needs JDK 21 and the Android SDK (`ANDROID_HOME`, default `~/Android/Sdk`);
Gradle comes with the wrapper. `make debug-android` builds the UI into
`client/dist/android/` (`npm run build:android`), packs it into the app and
installs `de.iguild.palaver.debug` via adb. The app serves the UI from its
assets under `https://appassets.androidplatform.net` and provides
`window.palaver` through a bridge script (`client/src/android/bridge.ts`,
native side `android/app/src/main/kotlin/…/NativeBridge.kt`): the session
is encrypted with an Android Keystore key, scrypt runs natively
(Bouncy Castle, checked against Node's output by `make test`).

Release signing reads `palaverStoreFile`, `palaverStorePassword`,
`palaverKeyAlias` and optionally `palaverKeyPassword` from
`~/.gradle/gradle.properties`; without them `make release-android` stops
before building, and nothing is ever signed with the debug key.

To try the app against a local server, forward its ports to the phone and
use `http://127.0.0.1:<port>` as the server address, as on the desktop:
`adb reverse tcp:18080 tcp:18080` (palaverd) and `adb reverse tcp:7880
tcp:7880` (LiveKit signalling). Media goes straight over the LAN: start
LiveKit with `--bind 0.0.0.0 --node-ip <LAN address>`. On Android 17 the app
asks for the local-network permission before joining voice on such a server.

![Android: voice channel](docs/screenshots/android-voice.png)

### Web

The same UI in a browser, at the server's own address
(`https://<server>`): `make web` builds it into `client/dist/web/`,
the server package `palaver-server` installs it to `/opt/palaver/web`, where
nginx serves it next to the API (the package's snippet `palaver-web.conf`,
with the CSP). The
browser bridge (`client/src/web/bridge.ts`) keeps the session in IndexedDB,
runs scrypt from `@noble/hashes` in a worker and shares the screen through
the browser's own picker. Current Chrome and Firefox, Safari from 16.4; the apps stay
the safer choice, since the web page comes from the server on every load
(docs/e2ee.md, "Limits").

## Running the server

To run a Palaver server for your group, follow [INSTALL.md](INSTALL.md) (updates: [UPDATE.md](UPDATE.md)):
step by step on Debian 13 or a derivative (Ubuntu, Linux Mint …), with the
packages `palaver-server` and `palaver-livekit` from the apt repository `https://palaver.social/apt/`.
There is no installer script. `palaverd -env /opt/palaver/etc/palaverd.env doctor`
(as the user `palaver`) checks an installation.

For development:

```sh
export PALAVER_DATABASE_URL='postgres:///palaver?host=/var/run/postgresql&port=5433'
palaverd serve                       # applies migrations, listens on 127.0.0.1:8080
palaverd invite -role Admin          # prints an invite code for the first admin
palaverd profile -name "Night Owls" -subtitle "Raid team"
                                     # sets the server's name and/or subtitle; without flags prints both
```

`PALAVER_LISTEN` changes the listen address. `PALAVER_LIVEKIT_API_URL` is
where palaverd itself reaches the LiveKit server API to see who is in which
voice channel (default: `PALAVER_LIVEKIT_URL` with `ws(s)` turned into
`http(s)`). `PALAVER_OPEN_REGISTRATION=true`
lets people register without an invite code (default `false`). Such
accounts wait until an admin lets them in; until then they only see the
landing channel. With an invite code an account is admitted at once.
`PALAVER_PRIVACY_URL` (https) is the server's privacy policy: every sign-up has
to accept it, and the time and address are stored with the account; clients
before 0.5.0 cannot sign up there. The links at sign-in lead to it and to
`PALAVER_IMPRINT_URL` (https), the server's legal notice; unset, they lead to
the pages of palaver.social.
`PALAVER_TRUSTED_PROXIES` lists the reverse proxies (addresses or CIDR
prefixes, comma-separated) whose `X-Forwarded-For` names the client for the
rate limits (default: localhost, where nginx connects from).
`PALAVER_AUDIT_DAYS` is how many days the audit log, IP addresses included,
is kept (default 14; [docs/audit.md](docs/audit.md)).
`PALAVER_PENDING_DAYS` deletes accounts that no admin has let in this many days
after sign-up, checked hourly (default: never).
`PALAVER_ATTACHMENTS_MEMBER_MB` (default 1024) and `PALAVER_ATTACHMENTS_SERVER_MB`
(default 10240) cap the stored files in MiB; `doctor` shows how much is used.

## API (first iteration)

Writes are limited per account, answered with `too_many_requests` (429) and
`Retry-After`: messages sent or edited 30, then one every 3 s; reactions 60,
then one per second; calls started 5, display name 5 and status line 5, then
one per minute each.

All requests and responses are JSON. Authenticated endpoints take
`Authorization: Bearer <token>`. Errors look like `{"error": "<code>"}`.

The sign-in endpoints (`/api/register`, `/api/login`, `/api/login/params`,
`/api/recovery/params`, `/api/recovery`) are rate limited: 30 requests at
once per IP address (IPv6: per /64, and four times as much per /48), then 20 a minute; 10 failed logins or
backup keys per username and IP address, then one a minute (checks of the
current password while signed in count per session, so strangers cannot lock
anyone out); at most 4 password hashes at the same time. Over a limit the answer is `429 too_many_requests` with
`Retry-After`.

| Method | Path | Permission | Purpose |
|---|---|---|---|
| GET | `/api/events` | session token as first message | server push over WebSocket, see below |
| GET | `/api/registration` | — | `open` (sign-up without invite allowed), `landing` (landing channel name), `privacy_url` (privacy policy to accept; absent: none), `imprint_url` (legal notice; absent: none) |
| POST | `/api/register` | invite code, or none if open | create an account: `privacy_accepted` (required true if the server has a `privacy_url`: `privacy_not_accepted`), `invite`, `username`, `password` (the client-derived login secret), `display_name` (required, unique ignoring case: `display_name_taken`), and the key material `salt`, `public_key`, `wrapped_private_key`, five `recovery` entries (see [docs/e2ee.md](docs/e2ee.md)); without invite the user is `pending`, and at most 50 accounts wait at a time (`too_many_pending`). Display names take no control or format characters (zero width, bidi) and are unique among members and guests, lookalikes included (`Iars` for `Lars`); letters of Cyrillic, Greek or Armenian do not mix with Latin ones |
| POST | `/api/register/username` | invite code, or none if open | `display_name`, `invite` → `username`: a free username derived from the display name (`invite_required`, `invalid_invite`); only for who may register, since it tells which names exist |
| POST | `/api/login/params` | — | `username` → `salt` for deriving the login secret (made up and stable for unknown usernames) |
| POST | `/api/login` | — | `username`, `password` (login secret) → `token`, `user`; banned accounts get `account_banned` |
| POST | `/api/recovery/params` | — | `username` → five backup key slots (`id` 0–4, wrapped private key); used slots and unknown usernames get made-up, stable entries |
| POST | `/api/recovery` | backup key | new password with a backup key; uses it up, ends other sessions and calls |
| GET | `/api/me/keys` | session | public key and wrapped identity key |
| PUT | `/api/me/signing-key` | session | publish the Ed25519 `signing_key` (set once) |
| POST | `/api/me/password` | session | new password: `current_auth_key`, `salt`, `auth_key`, `wrapped_private_key`; ends other sessions and the account's calls |
| PUT | `/api/me/backup-keys` | session | `auth_key` (current login secret) and five `recovery` entries replace all backup keys |
| DELETE | `/api/me` | session | `auth_key` (current login secret), `delete_messages`: deletes the own account for good (sessions, keys, roles, reactions, read markers); with `delete_messages` its messages too (as a deletion: gone, quotes say deleted), else they stay without author. The last admin cannot (`last_admin`) |
| PUT | `/api/me/identity-binding` | session | `identity_binding`: the own Ed25519 signature over the own X25519 public key (docs/e2ee.md, "Version 3"); set once, checked against the stored keys |
| GET | `/api/signing-keys` | `view_channel` | members' signing keys, to check signatures |
| POST | `/api/logout` | session | end the current session |
| GET | `/api/me` | session | current user and effective permissions |
| PUT | `/api/me/avatar` | session | raw PNG or JPEG body → updated user (see profile pictures below) |
| DELETE | `/api/me/avatar` | session | remove the profile picture → updated user |
| PUT | `/api/me/presence` | session | optional `idle`: seconds without input on the device (the desktop app sends it; palaverd disconnects from voice after 60 minutes without input on every device that reports it); `status`: `online`, `idle`, `dnd`, `invisible` (offline to others) or `offline`; clients send it every 30 s, 75 s of silence count as offline; optional `activity`: the game being played (at most 128 characters, one line; the desktop app on Linux sends it if the user shares it), shown to others as the member's `activity` while not offline or invisible |
| PUT | `/api/me/status-text` | session | `status_text`: the own status line shown in the profile card and the member list (at most 128 characters, one line; `""` clears it); returns the account; members get a `members` event |
| GET | `/api/members` | `view_channel` | admitted, unbanned accounts with `display_name`, `status`, `role_ids` and `voice` (`channel_id`, `muted`, `sharing`, `camera`, `server_muted`; from LiveKit, cached 2 s; only voice channels the caller may see); `username` only for admins and the caller's own account, since it is the login name) |
| PUT | `/api/me/last-channel` | session | `channel_id` of the text channel the user has open; returned as `last_channel_id` |
| GET | `/api/users/pending` | `admin` | accounts waiting to be let in |
| POST | `/api/users/{id}/approve` | `admin` | let a pending account in (with the default role) |
| POST | `/api/users/{id}/reject` | `admin` | delete a pending account |
| PUT | `/api/users/{id}/roles` | `admin` | `role_ids`: replace a member's roles (`last_admin` if no admin would be left) |
| GET | `/api/users/banned` | `admin` | banned accounts |
| POST, DELETE | `/api/users/{id}/ban` | `admin` | ban (ends sessions, leaves voice, blocks sign-in) or lift the ban |
| DELETE | `/api/users/{id}` | `admin` | remove an account for good; its messages stay without author |
| GET | `/api/roles` | `manage_channels` | list roles (`permissions`, `is_default`, `members`) |
| POST | `/api/roles` | `admin` | create a role: `name` (1–32), `permissions`, `position` |
| PATCH, DELETE | `/api/roles/{id}` | `admin` | change `name`, `permissions`, `position`; delete (not the default role: `role_is_default`) |
| GET | `/api/users/{id}/avatar` | session | the user's profile picture as 256 × 256 PNG (`ETag` = version); pictures of pending or banned accounts only for themselves and admins |
| GET | `/api/server` | session | the server's `name`, `subtitle` ("" when unset), `server_time`, `limits` and `stats.icon_version` for everyone; version, runtime and `livekit_url` for members; start time and database figures (`stats`) for admins |
| GET | `/api/server/audit` | `admin` | the audit log, newest first ([docs/audit.md](docs/audit.md)): `?before=` an entry ID for the next page, `?limit=` 1–200 (default 50), `?action=`, `?actor=` an account ID → `entries`, all known `actions`, `retention_days`; metadata only, never message contents, secrets or invite codes |
| PUT | `/api/server/afk` | `admin` | `channel_id` (a voice channel, or null) and `minutes` (15–60): where the desktop app moves idle members (`invalid_afk_channel`, `invalid_afk_minutes`); `GET /api/server` returns it as `afk` for members, with the fixed `voice_timeout_minutes` |
| PUT | `/api/server/header` | `admin` | `template`: how the sidebar head shows picture, name and address, one of `classic`, `calm`, `fibonacci`, `seal`, `switcher`, `watermark` (`invalid_header_template`); `GET /api/server` returns it as `header` for everyone |
| GET | `/api/server/log` | `admin` | the newest log records of palaverd (at most 1000, since its start), newest first; `?level=warn` or `error` leaves out the lesser ones |
| PATCH | `/api/server` | `admin` | `name` (1–64 characters): the server's name, shown instead of "Palaver" (`invalid_server_name`); `subtitle` (0–64 characters, "" removes it): a line under the name, e.g. the branch of an organisation (`invalid_server_subtitle`); both trimmed and optional, an absent one stays, at least one is needed → `name`, `subtitle` |
| GET | `/api/server/icon` | session | the server picture as PNG, in its own aspect ratio |
| PUT | `/api/server/icon` | `admin` | raw PNG or JPEG body → `icon_version`; kept whole with transparency, longer side 128–4096 px (scaled down above 512), at most 5 MiB (`icon_too_small`) |
| DELETE | `/api/server/icon` | `admin` | remove the server picture |
| GET | `/api/sounds` | session | the uploaded event sounds: `event`, `version`, `size` (docs/sounds.md) |
| GET | `/api/sounds/{event}` | session | an event's sound as Ogg Opus (`ETag` = version) |
| PUT, DELETE | `/api/sounds/{event}` | `admin` | raw Ogg Opus body (mono, ≤ 4 s, ≤ 128 KiB: `sound_not_mono`, `sound_too_long`, `sound_too_large`, `invalid_sound`); remove it. Clients get the event `sounds` |
| POST | `/api/invites` | `admin` | `role` (name; default: the default role), `max_uses` (1–100), `valid_hours` (≤ 720). An invite is only good while its creator is an admitted, unbanned admin; banning, demoting or deleting the creator deletes it |
| GET | `/api/invites` | `admin` | the usable invites, newest first: `id`, `role`, `bot`, `created_by` (null: `palaverd invite`), `uses`, `max_uses`, `expires_at`, `created_at`; never the code |
| DELETE | `/api/invites/{id}` | `admin` | revoke an invite |
| POST | `/api/guest-invites` | `admin` | `channel_id` (a voice channel, not the AFK channel: `invalid_channel`), `speak`, `screen_share`, `camera` (optional), `max_uses` (1–100), `valid_hours` (≤ 720) → `code`, `expires_at`; a guest invite (#170): voice only in that channel, no account; it never registers one. Bound to its creator like an invite |
| GET | `/api/guest-invites` | `admin` | the usable guest invites as above, with `channel`, `speak`, `screen_share`, `camera` instead of `role` and `bot` |
| DELETE | `/api/guest-invites/{id}` | `admin` | revoke a guest invite; the guests it admitted leave the call |
| POST | `/api/guest` | none (rate limited) | `code`, `display_name` (1–32, not a member's: `display_name_taken`) → `token` of a guest session and `guest` (`id`, `display_name`, `server_name`, `channel`, `speak`, `screen_share`, `camera`, `expires_at`); the session ends with the invite (`invalid_invite`) |
| GET, DELETE | `/api/guest` | guest token | the guest session; DELETE ends it and leaves the call. Guest tokens work on the `/api/guest` routes only |
| POST | `/api/guest/voice` | guest token | LiveKit URL and join token for the guest's channel; LiveKit identity `guest-<id>`, attribute `guest` = `1` |
| GET | `/api/guests` | `view_channel` | guests in the voice channels the caller may see: `id`, `display_name`, `voice` as in `/api/members` |
| GET | `/api/channels` | `view_channel` there (pending: landing channel only) | list channels the caller may see; `landing` marks where new accounts arrive, `permissions` what the caller may do there; `direct` marks the caller's direct-message channels, `peer` names the other member (null: account removed) |
| POST | `/api/direct` | admitted, `send_messages` | `user_id`: the direct-message channel with that member (admitted, not banned), created on first use (201) or the existing one (200); only the two see it, admins neither |
| POST | `/api/channels` | `manage_channels` | `kind` (`text`/`voice`), `name` (≤ 64 chars), `position` |
| PATCH | `/api/channels/{id}` | `manage_channels`, and sees the channel | change `name` and/or `position` |
| GET, PUT | `/api/channels/{id}/overrides` | `manage_channels`, and sees the channel | per role `allow` and `deny` of the channel flags (`view_channel`, `send_messages`, `connect`, `speak`, `screen_share`, `moderate`, `attach_files`, `camera`); PUT replaces all. Non-admins may only change flags they hold in the channel themselves (`forbidden`) |
| POST | `/api/channels/{id}/voice` | `connect` there | LiveKit URL and join token; grants follow the caller's permissions in the channel (screen-share sound needs `speak` as well as `screen_share`: any audio counts as speech) |
| PUT | `/api/channels/{id}/voice/{uid}/mute` | `moderate` there | `muted`: turn a member's microphone and screen-share sound off and keep them off (also after rejoining, until palaverd restarts), or allow it again; not for admins unless the caller is one |
| POST | `/api/channels/{id}/voice/{uid}/move` | `moderate` there and in the target | `channel_id`: move a member who is in this voice channel (`not_in_voice`) to another one they may enter (`move_target_forbidden`, `invalid_channel`); their client is told (`voice_move`) and joins it |
| DELETE | `/api/channels/{id}/voice/{uid}` | `moderate` there | disconnect a member from the voice channel (`not_in_voice`, `voice_unavailable`) |
| PUT, DELETE | `/api/channels/{id}/voice/guests/{gid}/mute`, `/api/channels/{id}/voice/guests/{gid}` | `moderate` there | mute a guest as above, or disconnect them; disconnecting ends the guest session and uses up the invite that admitted it (`not_in_voice`) |
| GET, POST | `/api/channels/{id}/messages` | read: may see the channel; write: `send_messages` | ciphertext with `key_version`, or `text` in the landing channel; `?before=` pages back, `?since_rev=` returns everything created, edited, deleted or reacted to since a revision; `reply_to` (a message id) makes a reply, and messages carry the quoted message and their `reactions`; in the landing channel `preview` holds the link preview the sender built (encrypted messages carry it inside `body`, docs/e2ee.md); `attachments` (up to 10 upload ids of the author in this channel, else `invalid_attachment`; needs `attach_files` there now, too) attaches files, and messages list theirs (`id`, `name`, `kind`, `type`, `size`, `width`, `height`). Voice channels have a chat too; the same endpoints serve it |
| POST | `/api/channels/{id}/attachments` | `send_messages` and `attach_files` there | raw body, `?name=`, optional `?width=`/`?height=` (pixels of an image or video) → the upload, waiting for its message for up to an hour. **Not end-to-end encrypted.** Images (PNG, JPEG, GIF, WebP), videos (MP4, WebM), UTF-8 text; `kind` `markdown` for `.md`/`.markdown`. At most 25 MiB (`attachment_too_large`), recognised by content (`unsupported_attachment`), 20 waiting per account (`too_many_uploads`), within the storage of the member (`member_storage_full`) and the server (`server_storage_full`); four uploads or copies at a time per server, others wait up to 30 s (`too_many_requests`) |
| GET | `/api/channels/{id}/attachments/{aid}` | may see the channel | the file, with range requests; files of deleted messages are gone. Text is always served as `text/plain`, with a sandbox CSP and `nosniff` |
| PATCH | `/api/channels/{id}/messages/{mid}` | author | replace the content; marks the message edited |
| DELETE | `/api/channels/{id}/messages/{mid}` | author or `moderate` | remove the content and the attached files (a tombstone stays for polling clients) |
| POST | `/api/channels/{id}/messages/{mid}/reactions` | `send_messages` | `emoji` in the landing channel, else `key_version` and `body` (encrypted); at most 20 per member and message |
| DELETE | `/api/channels/{id}/messages/{mid}/reactions/{rid}` | who reacted | take one's reaction back |
| GET | `/api/channels/{id}/motd` | may see the channel | the message of the day (`text` in the landing channel, else `key_version` and `body`), or `null`; the channel list carries `motd_rev` and `motd_seen_rev` |
| PUT, DELETE | `/api/channels/{id}/motd` | `admin` | set (a new revision; content as for messages, up to 2000 characters; `require_ack`: members see it until they confirm, else it counts as seen once shown) / remove the message of the day |
| PUT | `/api/channels/{id}/motd/seen` | may see the channel | `rev`: the caller has seen that revision |
| PUT | `/api/channels/{id}/read` | may see the channel | `message_id`: moves the caller's read marker; channels list `last_message_id` and `last_read_id` |
| GET | `/api/channels/{id}/keys` | `view_channel` | the channel's keys sealed to the caller, with `sealed_by` and the sealer's `signature` (null before version 3) |
| GET, POST | `/api/channels/{id}/keys/missing`, `/api/channels/{id}/keys` | `view_channel` | members' clients hand out and rotate channel keys; `missing` lists `recipients` with `public_key` and `identity_binding`, says `rotate`, `supersede` (the caller has had no usable key of the newest version for ten minutes and may create the next) and takes `?version=` (older versions, or the next one); writes with an older version answer `key_version_stale`; keys only for members who may hold them (else `invalid_keys`) |
| DELETE | `/api/channels/{id}/keys/{version}` | `view_channel` | drop the caller's own key of that version when it does not open on the device (sealed by someone else); the slot stays as a tombstone, so the caller still counts as a holder for rotation, and members' clients seal it again |
| DELETE | `/api/channels/{id}` | `manage_channels`, and sees the channel | delete a channel; the landing channel cannot be deleted (`channel_is_landing`) |

**Server push.** `GET /api/events` upgrades to a WebSocket. The client's
first message signs in: `{"type": "auth", "token": "<session token>"}`
(browsers cannot set headers on a WebSocket, and a token in the URL would end
up in logs). The server answers `{"type": "hello"}`, or
`{"type": "error", "error": "unauthenticated"}` and closes with 4001; the
sign-in must arrive within 3 s. Each IP address may open 20 connections at
once, then one every 3 s (429 before the upgrade), at most 64 connections may
be signing in at a time (8 per IP address), and an account keeps at most 10 (a
new one closes the oldest). A connection whose permissions fail to reload three
times in a row is closed; the client reconnects. Events say only what changed; the client fetches the details
over the REST API:

| Event | Who gets it | Meaning |
|---|---|---|
| `hello` | the connection | signed in; reload everything once (events may have been missed) |
| `channels` | who may see the channel; the own account after `read` | channel list or read markers changed |
| `messages` | who may see the channel | `channel_id` (and `rev` if known): messages created, edited, deleted or reacted to |
| `members` | admitted accounts | member list changed: status, voice channels, profile pictures, admissions |
| `pending` | admins | accounts waiting for approval changed |
| `server` | everyone | server name or picture changed |
| `me` | the account itself | own account changed (e.g. admitted) |
| `keys` | who may see the channel / admitted accounts | with `channel_id`: channel keys arrived; without: someone may lack keys |

The client reports its status over the same socket every 30 s:
`{"type": "presence", "status": "online"}` (like `PUT /api/me/presence`). The
server pings every 25 s; a connection silent for 75 s is closed. Behind nginx
the location needs the upgrade headers (INSTALL.md, step 8);
without them clients fall back to polling.

Account rules: username 3–32 characters from `A–Z a–z 0–9 _ . -`
(case-insensitive unique), display name up to 32 characters, password 10–256
characters.

Profile pictures: PNG or JPEG, at most 5 MiB, 128 to 4096 pixels per side.
The server crops a centred square, scales it to 256 × 256 and stores it
re-encoded as PNG, so no metadata survives. Users carry `avatar_version`
(null: none); voice join tokens pass it on as the participant attribute
`avatar`. Errors: `invalid_image`, `image_too_large` (413), `image_too_small`,
`image_dimensions_too_large`. The client states and checks the same limits
(`client/src/renderer/lib/avatar.svelte.ts`, `server/internal/avatar`).
Every account may upload five pictures at once, then one a minute, and the
server decodes at most two at a time (`too_many_requests`, 429).

## Support

[Buy me a coffee](https://buymeacoffee.com/gossardla)

## License

Copyright © 2026 lasse tech, Lars Gossard

Palaver is free software: you can redistribute it and/or modify it under the
terms of the GNU Affero General Public License as published by the Free
Software Foundation, either version 3 of the License, or (at your option) any
later version. See [LICENSE](LICENSE).

If you run a modified version as a network service, the AGPL requires you to
offer its source code to the users of that service.

Contact: lars@lasse-tech.de
