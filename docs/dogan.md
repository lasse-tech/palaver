# Dogan

Dogan (https://www.lasse-tech.de/dogan/) watches Palaver servers: which are
up, what they run, how much they are used. It is a separate, closed product
of lasse tech; `server/internal/dogan` keeps its own copy of the protocol and
imports nothing from it.

A server reports to Dogan only when its **owner** agreed, or when its
operator enrolled it in `palaverd.env`.

## What is sent

Counts and health only — never user names, channel names, message content,
IP addresses of members or anything else about a person. Every minute (Dogan
may ask for another interval; palaverd keeps it between one minute and one
hour):

- the server's name, public address, version, start time, whether open
  registration is on, the LiveKit address, Go version, OS and architecture;
- the SHA-256 of the server's icon; the icon itself (the PNG) only when
  Dogan holds another one;
- the number of accounts (and of accounts waiting for approval), of members
  online, in voice and sharing a screen, of voice channels, of messages in
  the last 24 hours, and the bytes taken by attachments;
- health: database latency and size, schema version, whether LiveKit
  answers, the number of LiveKit rooms, requests and server errors in the
  last five minutes, open event connections.

Dogan also checks the server from outside: the API, the LiveKit address and
both TLS certificates.

## The owner

Each server has one owner (`server_profile.owner_id`), the only account
that decides about Dogan. Until one is set, the oldest account with the
admin permission is the owner; if that account is deleted, the next oldest
admin becomes it. `palaverd owner <username>` sets it by hand.

## Consent

- When the owner signs in and has not decided yet, the client asks once:
  what is sent, where to, what for, how to withdraw, with a link to the
  privacy policy (lasse tech, Lars Gossard). *Zustimmen* / *Nein danke* /
  *Später*; *Später* asks again at the next start of the app.
- The decision is stored with time, the owner's account and the version of
  the consent text (`dogan_link.consent*`, `consentText` in
  `server/internal/api/dogan.go`). Raise that version when the text changes
  in substance.
- In the server details, area *Mitwirken* ("Contribute"), the owner finds
  *Mitwirken bei Dogan* and can
  switch it on and off at any time. Switching on shows the consent text
  again (*Zustimmen* / *Abbrechen*); only agreeing there turns it on.
  Switching off asks for confirmation: everything sent so far is deleted at
  once and cannot be restored.
- `PALAVER_DOGAN_ENROLL` in `palaverd.env` is the operator's consent; a no
  from the owner still wins.
- `PALAVER_DOGAN_URL=off` turns the whole feature off: no question, no
  setting.

## Public list of outposts

A second, separate consent. In the server details, below the monitoring,
the owner can show the server on Dogan's public list at
https://palaver.social/outposts.html. Ticking it shows what
becomes public (dialog `components/DoganListing`, *Zustimmen* /
*Abbrechen*); unticking takes the server off at once, without a question.
Listing needs the consent to Dogan: switching Dogan off clears it too.

Public per server: name, icon, address, whether it runs, Palaver version, whether
registration is open, its uptime, and the number of accounts, of members
online, in voice and of streams — these four only as far as the owner
releases them. Dogan's dashboard shows the same columns.

Stored in `dogan_link.listed*` with time, owner and the version of the
listing text (`listingText` in `server/internal/api/dogan.go`,
`doganListingText` in the client). Every heartbeat carries `server.listed`;
changing it sends a heartbeat at once, so the list follows within seconds.

## Released counts

Below the list switch, the owner releases four counts one by one:
accounts, members online, members in voice and streams (all on by
default). One
switched off does not leave the server: the heartbeat leaves it out and
names it in `usage.withheld` (`accounts`, which also drops
`accounts_pending`; `online`; `voice` also drops
`voice_channels_active` and `health.livekit_rooms`; `streams`). Dogan's
dashboard and its public list show a privacy symbol in its place, and the
list explains it in a footnote. Stored in `dogan_link.share_*`; changing
it sends a heartbeat at once.

## Protocol (v1)

1. **Joining.** With a one-time code: `POST /api/v1/enroll`. Without one
   (the owner agreed): `POST /api/v1/register` with the public key, the
   public address and the name. Dogan then calls
   `GET <public address>/api/dogan/challenge?nonce=…` and palaverd answers
   with the nonce signed under `dogan/register/v1` — only while it is
   registering, so the key signs nothing for anyone else. The public
   address is `PALAVER_PUBLIC_URL`, or the address the owner's client used
   when agreeing; Dogan requires HTTPS for it.
2. **Heartbeats**, signed under `dogan/heartbeat/v1`. When the web client
   is not at the public address (palaver.social: `/palaver/`,
   set up in lasse-tech/palaver-social), `PALAVER_WEB_URL` says where it is; it goes
   along as `server.web_url`, and the public list links there. It must be
   on the public address's host (#112).
3. **Icon.** Every heartbeat names the icon by its SHA-256 (`""`: none);
   Dogan answers with the one it holds. When they differ, palaverd uploads
   the PNG (`POST /api/v1/icon`, signed under `dogan/icon/v1`). Dogan
   serves it to its dashboard and the public list, cached for a day.
4. **Leaving.** `POST /api/v1/deregister`, signed under
   `dogan/deregister/v1`. Dogan deletes the server with its history and
   events at once. palaverd then replaces its key; joining again is a new
   server. If Dogan cannot be reached, palaverd has stopped sending anyway
   and keeps asking in the background (`leave_pending`).

The labels never change; a new scheme gets a new label. `dogan_test.go`
pins the signed messages.

If Dogan no longer knows the server (removed in its dashboard) while the
owner's consent stands, palaverd registers again after a minute.

## API

- `GET /api/server/dogan` (owner) → `{available, state, consent_at,
  dogan_url, public_url, configured, text}`; `state` is `off`,
  `undecided`, `declined`, `no_address`, `joining`, `reporting`, `failing`
  or `leaving`.
- `PUT /api/server/dogan` (owner) `{agree, text, public_url}` → the same,
  plus `deleted` when switching off. Errors: `not_owner`, `dogan_off`,
  `consent_outdated` (the client showed another version of the text).
- `PUT /api/server/dogan/listing` (owner) `{listed, text}` → as `GET`.
  Errors: `not_owner`, `dogan_off`, `dogan_not_agreed` (listing needs the
  consent to Dogan), `consent_outdated`.
- `GET /api/server/dogan` also carries `listed`, `listed_at`,
  `listing_text` and `share` (`{accounts, online, voice, streams}`).
- `PUT /api/server/dogan/share` (owner) `{accounts, online, voice, streams}` → as
  `GET`. Errors: `not_owner`, `dogan_off`.
- `GET /api/me` carries `server_owner: true` for the owner.
- Audit log: `dogan_consent_changed` with `agreed` and `deleted`;
  `dogan_listing_changed` with `listed`; `dogan_share_changed` with
  `accounts`, `online`, `voice` and `streams`.
