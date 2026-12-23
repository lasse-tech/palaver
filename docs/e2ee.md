# Palaver — End-to-end encrypted text messages

Status: **accepted** (2026-09-23), version 3 of the scheme. Version 2 adds
signed messages and reactions, key rotation, changing the password while
signed in and new backup keys (see "Version 2"); version 3 (2026-10-24)
authenticates channel keys against the server (see "Version 3");
everything written with earlier versions stays readable.

Text messages are end-to-end encrypted: the server stores and forwards
ciphertext it cannot read. Files attached to messages are not (see
"Limits"). The landing channel (#Allgemein) is the one
exception: people who are still waiting for an admin may read it, and anyone
can register, so encryption would protect nothing there. It is stored in
plain text and the client says so.

The server says which channel is the landing channel. A client pins the
first one it sees per server (`lib/landing.ts`); it can neither be deleted
nor moved, so a second channel that claims it later stays encrypted on that
device: the client sends no plain text there and accepts none. Plain text,
plain reactions and a plain message of the day count only in the pinned
landing channel, ciphertext only elsewhere (`lib/content.ts`), so a server
cannot slip plain text under a member's name into an encrypted channel.

## Goals and non-goals

- The server operator, a stolen database or a stolen backup reveals no
  message text of encrypted channels. Since version 3 this holds against
  an operator who changes the database too, within the limits of trust on
  first sight (see "Limits"): the server can neither slip a key of its own
  into a channel nor have members seal the channel key to a key of its
  own.
- A member who forgot their password gets back in with one of five backup
  keys, keeping all their messages.
- Since version 2: proof of authorship between members, and a new channel
  key when someone loses access.
- Not planned: hiding metadata (who wrote when, in which channel, how
  long); forward secrecy (see "Limits").

## Building blocks

Only what Electron ships: Node's `crypto.scrypt` in the main process and
WebCrypto in the renderer (X25519, Ed25519, HKDF-SHA-256, AES-256-GCM). No
third-party crypto code runs on the desktop. A browser or WebView without X25519
(Safari before 18.4, Chromium before 133) or Ed25519 (Safari before 17,
Chromium before 137) gets the missing one from
`@noble/curves` (MIT, audited), same bytes (`lib/curves.ts`, `npm run check:curves`). The Android app runs the same
renderer code in the system WebView; its scrypt comes from Bouncy Castle
(`MasterKey.kt`), checked byte for byte against Node's by a unit test.

| Purpose | Primitive |
|---|---|
| Password → master key | scrypt, N = 2^17, r = 8, p = 1 (128 MiB), 16-byte random salt, 32 bytes out |
| Master key → sub-keys | HKDF-SHA-256 with distinct `info` strings |
| Identity key pair | X25519 |
| Sealing a key for a member | ephemeral X25519 + HKDF + AES-256-GCM ("sealed box") |
| Channel key, messages | AES-256-GCM, 12-byte random nonce |
| Signatures (version 2) | Ed25519, seed derived from the identity key |

Argon2id would be the first choice for the password, but Electron's Node is
built on BoringSSL, which has none; scrypt with OWASP's parameters is the
memory-hard alternative that is available. (The server keeps hashing what
it receives with Argon2id, as before.)

## Keys

```
password ──scrypt(salt)──► master
                            ├─HKDF "palaver/auth/v1"──► auth key ──► sent to the server as the login secret
                            └─HKDF "palaver/wrap/v1"──► wrap key ──► never leaves the client

identity private key (X25519) ──AES-GCM(wrap key)──► stored on the server
                               ──AES-GCM(backup key i)──► stored on the server, i = 1…5

channel key (AES-256, per channel and version) ──sealed to each member's public key──► stored on the server

message ──AES-GCM(channel key)──► stored on the server
```

- **Login secret.** The client derives the auth key and sends it where it
  used to send the password. The password itself never leaves the device,
  so the server cannot derive the wrap key. The salt comes from the server
  before login (`POST /api/login/params`); for unknown usernames the server
  answers with a salt derived from a server secret, so the answer does not
  tell whether an account exists.
- **Identity key.** Generated on the device at registration. The server
  keeps the public key and the private key wrapped with the wrap key
  (AAD `palaver/identity/v1`).
- **Backup keys.** Five random 20-byte codes, shown as 32 characters of
  Crockford base32 in groups of four. Each yields, via HKDF, a wrap key
  (`palaver/recovery-wrap/v1`) and a verifier (`palaver/recovery-auth/v1`).
  The server stores the private key wrapped with each code, and SHA-256 of
  each verifier. Registration cannot be finished before the user has copied
  or saved the codes. A code works once: it lets the user set a new
  password, and is then used up. Before recovery the client asks for the
  wrapped keys (`POST /api/recovery/params`): always five slots numbered
  0–4, with made-up, stable entries for used codes and unknown usernames,
  so the answer tells nothing about the account.
- **Channel keys.** A random AES-256 key per encrypted text channel and
  version. For every member it is sealed to their public key: an ephemeral
  X25519 key pair, HKDF over the shared secret (salt = ephemeral public key
  ‖ recipient public key, info = `palaver/channel-key/v1|channel:<id>|version:<v>`),
  AES-GCM with the same info as AAD. The server stores the ephemeral public
  key, nonce and ciphertext per member.
- **Messages.** AES-GCM with the channel key; the plaintext is JSON
  (`{"text": "…"}`) so later versions can add fields. A mention in the text is
  `<@user id>`, so it names the account whatever its display name; clients
  show the current name. AAD =
  `palaver/message/v1|channel:<id>|author:<user id>|version:<v>`, so the
  server cannot move a message to another channel or attribute it to
  someone else without decryption failing.

- **Reactions.** An emoji reaction is encrypted like a message: AES-GCM
  with the channel key, plaintext `{"emoji": "…"}`, AAD =
  `palaver/reaction/v1|channel:<id>|message:<message id>|author:<user id>|version:<v>`,
  so the server can neither read it nor move it to another message or
  member. The server therefore cannot tell two reactions apart; clients
  group them by emoji, and the server caps them at 20 per member and
  message. In the landing channel the emoji is stored in plain text.
- **Direct messages.** A direct-message channel is an encrypted text
  channel whose viewers are exactly its two members (not admins), or the
  one member of a conversation with oneself; its
  keys are handed out and rotated like any channel's. When one member is
  banned, the other's client rotates the key; the conversation stays
  readable, writing stops. The server knows who writes to whom.
- **Replies.** Which message a reply answers is not encrypted: the server
  keeps the link and hands out the quoted message with the reply, as
  ciphertext.
- **Link previews.** The sender's device fetches the page of a message's
  first link (public http(s) addresses only) and builds title,
  description, site name and a small thumbnail (at most 16 KiB). They
  travel inside the message's ciphertext as the string field `preview`
  (JSON), with a second signature `psig` over `JSON.stringify([text,
  preview])` with the prefix
  `palaver/preview-sig/v1|channel:<id>|author:<user id>|version:<v>|`.
  The text signature stays as it was, so clients without previews still
  verify the message and ignore the preview; a preview whose signature
  fails is dropped and the message counts as "invalid". Neither the
  server nor the readers contact the site; the site sees the sender's
  address, as if they had opened the link. In the landing channel the
  preview is stored next to the plain text.
- **Message of the day.** An admin's message of the day for an encrypted
  channel is encrypted with the channel key and signed like a message,
  but under its own labels (AAD
  `palaver/motd/v1|channel:<id>|author:<user id>|version:<v>`, signature
  prefix `palaver/motd-sig/v1|…|`), so it cannot pass as a message. In the
  landing channel it is plain text. The server knows who has seen which
  revision.
- **Forwarding.** A forwarded message is encrypted again with the target
  channel's key and signed by the forwarder. Where it came from (original
  author's name, channel name, time) travels as the string field
  `forward` (JSON) with its own signature `fsig` over
  `JSON.stringify([text, forward])` with the prefix
  `palaver/forward-sig/v1|channel:<id>|author:<user id>|version:<v>|`.
  That origin is the forwarder's statement: the original author's
  signature does not travel along. The client offers only encrypted
  channels as targets, so nothing leaves encryption by forwarding.
  The message's files come along: the server copies each into the target
  channel as an upload of the forwarder (`POST /api/channels/{id}/attachments/copy`,
  only for files the forwarder may see and with `attach_files` in the
  target), and the copies' ids are signed with the message like fresh
  uploads. Files are stored unencrypted either way.

## Who hands out channel keys

The server cannot, it never sees them. Every client that holds a channel's
key checks regularly (and right after an admin lets someone in) whether
members lack it, and seals it for them. The first client that sees an
encrypted channel without any key creates version 1. So a new member can
read the whole history as soon as any member's client has been online once.

When someone loses access, the channel gets a new key version (see
"Rotation" below). New members also get the older versions from any
member's client that holds them, so they read the history from before the
rotation too; members who lost access are not offered any version again.

The server only accepts keys for members who may hold them, but it cannot
tell a sealed key from garbage, and the first key stored for a member and
version wins. So a key holder could put garbage in a member's slot before
the honest clients get there. A client whose own key does not open
(AES-GCM fails) drops it (`DELETE /api/channels/{id}/keys/{version}`); the
server empties that slot, logs who wrote it, and tells the members'
clients, which seal the real key again. The emptied row stays as a
tombstone, so the member still counts as a holder of that version: if they
lose access later, the channel still rotates. Slots the member sealed
themselves cannot be dropped this way, so nobody throws away a key they
may be the only holder of.

A member who holds no usable slot of the newest version ten minutes after
it was created (left out by its creator, or sealed garbage) may create the
next version themselves (`supersede` in `…/keys/missing`; palaverd checks
the same in `AddChannelKeys`). So a creator who keeps the key to themselves
cannot lock the others out of writing.

## Version 2

### Signatures

- **Signing key.** Every account has an Ed25519 key pair. The private key
  is not stored anywhere: the client derives its 32-byte seed from the
  identity key, HKDF-SHA-256 over the identity's PKCS#8 bytes with info
  `palaver/signing-seed/v1`. Whoever can open the identity (password or
  backup key) therefore has the signing key, it survives password changes
  and recovery, and it never changes. The public half is published once
  (`PUT /api/me/signing-key`); the client does that at every start, which
  gives accounts from before version 2 theirs.
- **Messages.** Plaintext `{"text": "…", "sig": "<base64>"}`, encrypted
  as in version 1 but with AAD
  `palaver/message/v2|channel:<id>|author:<user id>|version:<v>`. The
  signature covers
  `palaver/message-sig/v2|channel:<id>|author:<user id>|version:<v>|` ‖ the
  UTF-8 text.
- **Reactions.** The same with `{"emoji": "…", "sig": "…"}`, AAD
  `palaver/reaction/v2|channel:<id>|message:<id>|author:<id>|version:<v>`
  and signed data `palaver/reaction-sig/v2|…same fields…|` ‖ the emoji.
- **Attached files.** A message with files adds `"files": "[<id>, …]"`
  (the upload ids as a JSON array) and `"xsig"`, a signature over
  `palaver/files-sig/v1|channel:<id>|author:<user id>|version:<v>|` ‖
  `JSON.stringify([text, files])`, like the link preview (`psig`) and the
  forward (`fsig`). A client shows only the files whose ids the author
  signed, so the server cannot attach others to a message. The files
  themselves are **not** encrypted (see "Limits"). Editing signs the same
  ids again with the new text.
- **Reading.** A client tries the version 2 AAD first and falls back to
  version 1. It checks the signature with the author's published key and
  shows the result: nothing when valid, a quiet "(ungeprüft)" while the
  key is not known yet, "(unsigniert)" for version 1 messages, and
  "Signatur ungültig" in red when the signature does not match. Reactions
  with an invalid signature are not counted.
- **Pinning.** The server hands out the signing keys
  (`GET /api/signing-keys`). A client pins the first key it sees for each
  member on the device; if the server later hands out another one, that
  member's signatures count as invalid. Since the key is derived, a
  legitimate change never happens.

### Rotation

- The server marks a channel for rotation when a holder of its current key
  version may no longer see the channel (found by query, for example after
  a role change, a channel override that denies `view_channel`, or a ban;
  `store.ChannelViewers` decides who may see it) or was deleted (a trigger sets
  `channels.key_rotation_needed`, because the deleted account's keys are
  gone with it). `GET /api/channels/{id}/keys/missing` says so in
  `rotate`.
- The next client that holds the current version creates version n + 1 and
  seals it only for the members who may see the channel now
  (`…/keys/missing?version=n+1`). Only a holder of version n may create
  n + 1, and only one at a time; the flag clears then.
- From then on the server refuses new messages, edits and reactions with an
  older version (`key_version_stale`); the client loads the new key and
  writes again. Older versions stay, for reading the history.
- What a removed member already had stays readable to them: rotation
  protects what is written afterwards.

### Password and backup keys while signed in

- **Changing the password** (`POST /api/me/password`): the client derives
  the current login secret from the current password (the server checks
  it), picks a new salt, derives the new login secret and wrap key, and
  wraps the identity anew. The server replaces hash, salt and wrapped key
  and ends every other session of the account.
- **New backup keys** (`PUT /api/me/backup-keys`): after the password is
  checked on the device (it must open the identity), the client makes five
  new backup keys and shows them like at registration. Only once they are
  copied or saved does it send them, with the current login secret; the
  server replaces all old ones, used or not.

### Signing in another device

A device without keyboard, such as the Xbox, signs in by QR code with the
Android app (`lib/device-link.ts`, `server/internal/api/devicelink.go`):

1. The new device picks the server, generates a one-time X25519 key pair
   and opens a link (`POST /api/device-links`), getting an id and a secret.
   It shows `palaver-link:1?s=<server>&i=<id>&k=<public key>` as a QR code;
   the secret stays on the device.
2. The Android app scans it with Google's code scanner, checks that the
   server is its own, asks, and seals the identity key to the shown public
   key like a channel key (ephemeral X25519, HKDF, AES-GCM, info and AAD
   `palaver/device-link/v1|link:<id>`). It sends the sealed key
   (`POST /api/device-links/{id}/approve`); palaverd keeps the approval; the session
   for that account is created when the new device claims it, so a link
   that expires unclaimed leaves none behind.
3. The new device claims the link with its secret
   (`POST /api/device-links/{id}/claim`, waiting up to 25 s per request) and
   gets the session token and the sealed key, which only it can open.

palaverd sees the token it issues, never the identity key. Links live in
memory for five minutes and are gone once claimed; the claim fails once the
approving session has ended. An address (IPv6: its /64) holds at most five
open links, an IPv6 /48 twenty (`429 too_many_requests`). A session that
came from a link cannot approve links itself (`403 forbidden`), and it
shares the budget of failed password checks of the session that approved
it (`sessions.parent_hash`), so new sessions never bring a fresh budget. Whoever approves a code
signs that device in to their account: like any QR sign-in, it works only
if the user scans their own screen.

### Signing in the phone

The other way round, for a phone that is new to a server (several servers,
#135): a signed-in desktop or web client shows the code, the Android app
scans it at sign-in. Same endpoints and label, other roles:

1. The signed-in device opens a link (`POST /api/device-links`), generates
   an *exportable* one-time X25519 key pair, seals the identity to it as in
   step 2 above and approves the link at once.
2. It shows `palaver-join:1?s=<server>&i=<id>&c=<secret>&k=<private key,
   PKCS#8>&p=<public key>` as a QR code (base64url), renewed every four
   minutes while the dialog is open.
3. The phone claims the link with the secret, opens the identity with the
   private key from the code and is signed in; a second claim fails.

The Android app scans with its own scanner (QR button at sign-in) and signs
in at once. It also takes `palaver-join:` as a link, so the system camera
can open it; any web page or app can fire such a link, so the app asks
first ("Sign this device in on <server>?", `components/JoinLinkConfirm`)
and claims only on yes.

The code is the account: whoever reads it while it is valid signs in
without asking. Lars chose this over a confirmation on the signed-in device
(which would need a new endpoint on every server). The dialog hides the code
while this client shares its screen. The session is created only when the
phone claims the link, and only while the approving session is still valid:
logout, a password change, recovery or a ban void every approved, unclaimed
link of that session (`404 device_link_expired`). The dialog drops its
previous code when it renews and the last one when it closes
(`DELETE /api/device-links/{id}`); a code never scanned leaves nothing.

## Version 3

Version 2 left the channel keys to the server's word: a slot was a sealed
box anyone could make with a member's public key, and the clients sealed
the channel key to whatever public key the server named for a member. An
operator who writes to the database could so read every channel (#171).
Version 3 adds two signatures, both with the member's Ed25519 signing key
(see "Signatures"):

| What | Signed data |
|---|---|
| Identity binding: a member vouches for their X25519 public key | `palaver/identity-binding/v1\|user:<id>\|` ‖ the raw public key |
| Key slot: the sealer vouches for one sealed channel key | `palaver/channel-key-sig/v1\|channel:<id>\|version:<v>\|recipient:<user id>\|` ‖ the recipient's raw public key ‖ the sealed key |

- **Publishing.** The client publishes its binding right after its signing
  key, at every start (`PUT /api/me/identity-binding`, set once). palaverd
  checks it against the stored keys so it stores no garbage; the clients
  check it themselves.
- **Sealing.** A client seals a channel key only to its own public key,
  to a public key its member's pinned signing key vouches for, or, for an
  account that never published a binding (a client before version 3), to
  the public key it saw first for that account on this device. A changed
  public key, a binding that does not verify, a member whose signing key
  changed, and an account without a binding that once had one are left out
  (`palaver.recipient-keys.<server>` on the device). Every slot it writes
  carries its signature.
- **Writing.** A client writes (messages, reactions, minutes, templates,
  the message of the day) only with the newest version it holds, and only
  if a member whose signing key it has pinned signed its slot. A newest
  version without such a signature (written by a client before version 3,
  or by the server) is replaced: the client creates the next version,
  signed. Older versions stay readable for the history either way.
- **Transition.** Every channel therefore gets one new key version as
  soon as the first version 3 client opens it. Clients before version 3
  keep working: they receive keys (trusted on first sight) and do not
  check signatures. Once a client has seen a server speak version 3, a
  server that stops returning signatures no longer counts as an older one
  (`palaver.e2ee-v3.<server>`).
- **Bot.** `palaver-bot` publishes its binding, pins the members'
  signing keys in its state directory and posts only with a signed key.

## Minutes in a voice channel

Minutes (#120) are one shared Markdown document per voice channel while
they run. The clients edit it with Yjs (a CRDT); every Yjs update and
every cursor report is encrypted with the channel key, like a message:

| What | Label (AES-256-GCM additional data) |
|---|---|
| Yjs update | `palaver/minutes/v1\|channel:<id>\|minutes:<id>\|author:<user>\|version:<key version>` |
| Cursor report (Yjs awareness) | `palaver/minutes-awareness/v1\|channel:<id>\|minutes:<id>\|author:<user>\|version:<key version>` |
| Template (name and Markdown, JSON) | `palaver/minutes-template/v1\|channel:<id>\|author:<user>\|version:<key version>` |

- palaverd stores the updates (`minutes_updates`) so latecomers get the
  state, and pushes each new one over the event socket; cursor reports it
  only passes on. It records the author of each update from the session,
  and the label binds the ciphertext to that author, the channel and the
  minutes: the server cannot move an update between them.
- Updates are **not signed**: the minutes show no authorship per
  character, so a signature would prove nothing a reader sees. A member
  who holds the channel key could write an update under another member's
  name only by getting the server to record it that way.
- Names and colours of others' cursors come from the member list, never
  from the report; a report may only speak for its author's own Yjs
  clients.
- A voice channel keeps up to 20 **templates** for its minutes
  (`minutes_templates`), name and text encrypted like the updates; whoever
  may manage channels writes them, everyone who sees the channel reads
  them. The server knows how many there are and how long, not what they
  say.
- A client that merges many stored updates writes back one update holding
  them all (compaction), encrypted with the current key.
- Ending the minutes deletes them on the server. Before that, the client
  posts them to the channel's chat as a Markdown file; like every
  attachment, that file is **not** end-to-end encrypted (see "Limits"), the
  line of text with it is.

## On the device

After login the client holds the private identity key in memory and keeps
it on disk the same way as the session: encrypted with the OS keyring, or,
where there is none, in a file only the user can read. The web client
keeps it in the browser's IndexedDB, encrypted under a non-extractable
key (see "Limits"). On sign-out it is
deleted. Asking the keyring can take many seconds; quitting in that time
waits for the save (up to 30 s), so the next start does not ask for the
password again.

## Limits

- **Attached files are not end-to-end encrypted.** Images, videos, text
  and Markdown files attached to messages are stored in plain text on the
  server (`attachments`), with their file names, sizes and pixel sizes: the
  server operator, a stolen database or a stolen backup reveals them. That
  was a deliberate choice: the server checks each file's type by its
  content and serves it with a fixed, harmless type, and videos stream with
  range requests. Only members who may see the channel can fetch them, and
  deleting the message deletes its files. The client says so at the
  composer and in the file viewer; the permission `attach_files` lets an
  admin take uploads away per role and channel. Which files belong to a
  message is signed (see "Signatures"), so the server cannot swap them.

- **Garbage keys from a persistent key holder.** A dropped slot is sealed
  again by whichever client comes first; a key holder who keeps racing
  the honest clients can repeat the trick, and a member who creates key
  versions for themselves alone keeps the others waiting ten minutes each
  time. The members recover on their own, and palaverd's log names who
  wrote each broken slot ("channel key reported as not opening") and the
  audit log who created each version, so an admin can ban them.
- **Reports of broken keys cannot be checked.** The server never sees a
  channel key, so it takes the recipient's word that theirs does not open.
  A member could drop a good key and so point at whoever sealed it. One
  log entry is therefore no proof; several against the same sealer from
  different members are.
- **Authorship of old messages.** Messages and reactions from version 1
  carry no signature; they are marked "(unsigniert)". Someone who holds a
  channel key and can write to the database could still plant an unsigned
  message under another name; it shows as unsigned, not as valid.
- **Trust in the first signing key.** The first key a client sees for a
  member comes from the server. A server that lies from the start is not
  detected; comparing keys out of band is not offered yet. Version 3 builds
  on these pins, so the same holds for channel keys: an operator who hands
  a device a false signing key for a member before it ever saw the real
  one can get channel keys sealed to themselves. Accounts whose client
  predates version 3 have no binding; their public key is trusted the
  first time a device seals to them.
- **Membership comes from the server.** Who may hold a channel's key is
  the server's word (roles, overrides, admissions). An operator can create
  an account, let it into a channel and so receive the keys; it shows as a
  member like any other, and the audit log names it. Nothing alerts the
  other members that a new key recipient was added.
- **The landing channel is pinned on first sight.** A server that marks a
  private channel as the landing channel before a device ever saw the real
  one gets plain text from that device.
- **No forward secrecy.** Whoever once had a channel key can read
  everything written with that version, also after leaving. Rotation only
  protects what comes after it.
- **Metadata.** The server knows who wrote when to which channel, how
  long each message is (a link preview makes it longer), which message
  answers which, and who reacted to what how often (not with which emoji).
  For minutes it knows who writes when and how much, and roughly how often
  each writer's cursor moves.
- **Minutes posted when they end** become an attachment, stored in plain
  text on the server like any other file.
- **The client is trusted.** Whoever controls the client code (or the
  machine) can read everything, as with every E2EE messenger.
- **The web client comes from the server.** In a browser the page, and
  with it this whole scheme, is loaded from the server on every visit. A
  server that turns hostile (or whoever takes it over) could ship code that
  sends password, keys or messages out, and nobody would notice the next
  time the page loads. The desktop and Android apps are installed once and
  do not have this weakness; for sensitive channels they are the better
  choice. The web client also keeps the session and identity key in the
  browser profile (IndexedDB, under a key the page cannot export but can
  use), not in the OS keyring.
