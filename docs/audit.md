# Audit log

palaverd records who changed what on the server in the table `audit_log`
(migration 0018). Admins read it in the server dialog, tab "Audit"
(`GET /api/server/audit`). It exists for moderation and security: finding
out who banned whom, who changed a role, where failed sign-ins came from.

## What an entry holds

| Field | Meaning |
|---|---|
| `id`, `at` | order and time (`clock_timestamp()`, the moment of the insert) |
| `actor_id`, `actor_name` | who acted, with the display name *at the time*; `actor_id` becomes null when the account is deleted, the name stays. Null for failed sign-ins and the command line |
| `action` | what happened, one of the names below |
| `target_type`, `target_id`, `target_name` | what it was about: `user`, `role`, `message`, `attachment`, `sound`, `server`; the name at the time |
| `channel_id`, `channel_name` | where, with the name at the time |
| `details` | JSON with the metadata of the action (below) |
| `ip` | the client's address (behind the proxy: the one nginx saw), for bans |

Names are copied, not joined, so an entry stays readable after a rename or
deletion; IDs have no foreign keys except the actor's.

## Never recorded

The audit log is metadata only and keeps the rules of
[e2ee.md](e2ee.md):

- no message text, no ciphertext, no message of the day, no reactions,
  no link previews
- no passwords, login secrets, key material, backup keys, session tokens
- no invite codes (whoever reads the log could use them), only role, uses
  and validity
- no file contents and no file names (names can say more than one wants);
  only ID, size, kind and MIME type
- no usernames typed at a failed sign-in unless they belong to an account:
  people type their password into the wrong field

## Actions

| Action | Route | Details |
|---|---|---|
| `account_registered` | `POST /api/register` | `via` (`invite`/`open`), `pending` |
| `login` | `POST /api/login` | |
| `login_failed` | `POST /api/login` | `reason`: `invalid_credentials` (target: the account), `unknown_account` (no target), `account_banned` |
| `logout` | `POST /api/logout` | |
| `device_linked` | `POST /api/device-links/{id}/approve` | another device signed in by QR code; its sign-in follows as `login` with `via`: `device_link` |
| `password_changed` | `POST /api/me/password` | |
| `password_check_failed` | password change, backup keys, account deletion with a wrong current password | `operation` |
| `account_recovered` | `POST /api/recovery` | `backup_key` (slot 0–4, not the key) |
| `recovery_failed` | `POST /api/recovery` | `reason` |
| `backup_keys_replaced` | `PUT /api/me/backup-keys` | |
| `signing_key_set` | `PUT /api/me/signing-key` | |
| `identity_binding_set` | `PUT /api/me/identity-binding` | |
| `account_deleted` | `DELETE /api/me` | `delete_messages`, `pending`; the actor keeps only the name |
| `avatar_set`, `avatar_removed` | `PUT`/`DELETE /api/me/avatar` | `size` |
| `display_name_changed` | `PUT /api/me/display-name` | `previous` (the name before; the target name is the new one) |
| `user_approved`, `user_rejected` | `POST /api/users/{id}/approve`, `…/reject` | |
| `user_banned`, `user_unbanned` | `POST`/`DELETE /api/users/{id}/ban` | |
| `user_deleted` | `DELETE /api/users/{id}` | |
| `user_roles_changed` | `PUT /api/users/{id}/roles` | `roles` from → to (names) |
| `bot_status_set` | `PUT /api/users/{id}/status-text` | target: the bot; `status_text` (the new line, empty: removed) |
| `role_created`, `role_updated`, `role_deleted` | `/api/roles` | `permissions`, `position`, `name` (from → to, only what changed); `members` on deletion |
| `server_renamed` | `PATCH /api/server`, `palaverd profile` | `name` from → to (only when it changed); `source: cli` from the command line |
| `server_subtitle_changed` | `PATCH /api/server`, `palaverd profile` | `subtitle` from → to (only when it changed); `source: cli` from the command line |
| `server_icon_set`, `server_icon_removed` | `PUT`/`DELETE /api/server/icon` | `size` |
| `server_header_changed` | `PUT /api/server/header` | `template` from → to (only when it changed) |
| `dogan_listing_changed` | `PUT /api/server/dogan/listing` | `listed` — the server on Dogan's public list of outposts or off it (docs/dogan.md) |
| `dogan_consent_changed` | `PUT /api/server/dogan` | `agreed`; `deleted` — Dogan confirmed it deleted the server's data (docs/dogan.md) |
| `afk_changed` | `PUT /api/server/afk` | `channel` (name, empty: none), `minutes` |
| `invite_created` | `POST /api/invites`, `palaverd invite` | target: the role; `max_uses`, `valid_hours`, `source: cli` from the command line |
| `guest_invite_created` | `POST /api/guest-invites` | the voice channel; `max_uses`, `valid_hours`, `speak`, `screen_share`, `camera` |
| `invite_revoked` | `DELETE /api/invites/{id}` | target: the role; `bot` |
| `guest_invite_revoked` | `DELETE /api/guest-invites/{id}` | the voice channel; `guests` (sessions it ended) |
| `guest_admitted` | `POST /api/guest` | actor: the guest's name, no account (`guest`); the voice channel |
| `sound_set`, `sound_removed` | `PUT`/`DELETE /api/sounds/{event}` | target: the event; `size` |
| `channel_created`, `channel_updated`, `channel_deleted` | `/api/channels` | `kind`, `position`, `name` from → to |
| `channel_overrides_changed` | `PUT /api/channels/{id}/overrides` | `overrides` from → to (role, allowed and denied flags); only when something changed |
| `motd_set`, `motd_cleared` | `PUT`/`DELETE /api/channels/{id}/motd` | `require_ack` |
| `message_deleted` | `DELETE /api/channels/{id}/messages/{mid}` | `own` (the author) or a moderator (`author`, `author_id`) |
| `attachment_uploaded` | `POST /api/channels/{id}/attachments` | `size`, `kind`, `type` |
| `channel_key_created` | `POST /api/channels/{id}/keys` with a new version (first key or rotation) | `version`, `members` (how many got it) |
| `channel_key_dropped` | `DELETE /api/channels/{id}/keys/{version}` | `version`, `sealed_by` |
| `minutes_started`, `minutes_ended` | `POST /api/channels/{id}/minutes`, `DELETE /api/channels/{id}/minutes/{mid}` | the voice channel; never what was written |
| `minutes_template_set`, `minutes_template_deleted` | `POST`/`PUT`/`DELETE /api/channels/{id}/minutes/templates…` | the voice channel; never the template's name or text |
| `voice_joined` | `POST /api/channels/{id}/voice`, `POST /api/guest/voice` | a join token was issued; LiveKit admits the client; guests as actor name with `guest` |
| `voice_kicked` | `DELETE /api/channels/{id}/voice/{uid}`, `…/voice/guests/{gid}` | target type `guest` for guests |
| `voice_moved` | `POST /api/channels/{id}/voice/{uid}/move` | `to` (the channel's name) |
| `voice_muted`, `voice_unmuted` | `PUT /api/channels/{id}/voice/{uid}/mute` | `applied_now` (false: LiveKit was unreachable, the mute holds from the next join) |

Action names are stored: never rename one; add new ones to
`server/internal/api/audit.go` (`auditActions`) and to the client's texts.

## Deliberately not recorded

- **Posting, editing and reacting to messages**: the most frequent events
  by far; the messages table already has author and time, and a second
  trail of who writes when would be surveillance without a moderation use.
- **Reads and routine state**: every `GET`, read markers, the last channel,
  presence, "message of the day seen", login and recovery parameters.
- **Handing out existing channel keys** (`POST …/keys` for a version that
  exists): members' clients do that all the time; only new versions are
  recorded.
- **Event connections** (`GET /api/events`): one per client, reconnecting.
- **Rejected requests** (400, 403, 404, 429): invalid input and rate limits
  say nothing about what changed and would let anyone fill the log. Wrong
  passwords and backup keys are the exception, they are what an admin looks
  for.
- **What the server does on its own**: pruning sessions, uploads
  and pending accounts (`PALAVER_PENDING_DAYS`), voice
  rules applied by the watcher (disconnecting someone who lost a
  permission follows from a recorded role or override change).

## Direct messages

Direct messages stay out of the audit log altogether (Lars, 2026-09-23):
admins do not see them (`store.ChannelPermissions`), and who
writes with whom is the two members' business. Opening one is not
recorded, and `audit()` drops every entry about a direct-message channel
(uploads, deletions, key changes).

## Writing and retention

An entry is written in the request, after the action succeeded, with a
context that survives the client leaving (5 s at most). A failed insert is
logged (`write audit log`) and does not fail the request. One indexed row
costs well under a millisecond; a buffered writer goroutine would have to
drain on shutdown while `http.Server.Shutdown` still runs handlers, and
could lose entries when palaverd is killed, so it is not used.

palaverd deletes entries older than `PALAVER_AUDIT_DAYS` (default 14, the
privacy policy's promise for logs) every hour, together with expired
sessions. IP addresses go with their entries.

## API

`GET /api/server/audit` (admins): `?before=` an entry ID (older page),
`?limit=` 1–200 (default 50), `?action=` one of the actions, `?actor=` an
account ID. Answers `{"entries": [...], "actions": [...], "retention_days":
14}`, newest first; a page shorter than the limit is the last. Anything
else is `bad_request`.
