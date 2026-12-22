// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Data shapes and constants of the app server's HTTP API.

import type { LinkPreview } from "./preview";

export interface User {
  id: number;
  username: string;
  display_name: string;
  created_at: string;
  /** Changes with every new profile picture; null means none. */
  avatar_version: number | null;
  /** Registered without an invite and waiting for an admin. */
  pending: boolean;
  /** The text channel the user had open last. */
  last_channel_id: number | null;
  /** Banned accounts cannot sign in (listed for admins only). */
  banned: boolean;
  /** The own status line ("raidet heute bis 23 Uhr"); empty: none. */
  status_text: string;
  /** When the status line clears itself; null or absent (older servers): it stays. */
  status_text_expires_at?: string | null;
  /** A bot account: made with a bot invite, shown with a badge. */
  bot: boolean;
  /** Given by an admin; empty: none. Missing: server before 0.6. */
  title?: string;
  /** Name of the highest role shown as a title; empty: none. */
  role_title?: string;
  /** The account hides its title. */
  hide_title?: boolean;
}

/** Key material for the server, base64 as Go encodes []byte. */
export interface KeysPayload {
  salt: string;
  public_key: string;
  wrapped_private_key: string;
  recovery: { verifier: string; wrapped_private_key: string }[];
}

/** Plain text for the landing channel, ciphertext everywhere else. */
export type MessageContent = { text: string; preview?: LinkPreview } | { key_version: number; body: string };

/** The emoji in plain text in the landing channel, encrypted everywhere else. */
export type ReactionContent = { emoji: string } | { key_version: number; body: string };

export interface MessageAuthor {
  id: number;
  display_name: string;
  avatar_version: number | null;
}

/** The message a reply answers, as it is now. */
export interface QuotedMessage {
  id: number;
  author: MessageAuthor | null;
  deleted: boolean;
  key_version?: number;
  text?: string;
  body?: string;
}

export interface Reaction {
  id: number;
  user_id: number;
  key_version?: number;
  emoji?: string;
  body?: string;
}

/** A text message; text for the plain landing channel, else key_version and body. */
export interface Message {
  id: number;
  /** Changes with every create, edit and deletion (for polling). */
  rev: number;
  edited_at: string | null;
  /** A deletion: no content. */
  deleted: boolean;
  author: MessageAuthor | null;
  created_at: string;
  key_version?: number;
  text?: string;
  body?: string;
  reply_to?: QuotedMessage;
  /** Link preview of a plain message (landing channel); encrypted ones carry it inside body. */
  preview?: unknown;
  reactions: Reaction[];
  /** Files the message carries; stored unencrypted on the server. */
  attachments?: Attachment[];
}

/** What a file attached to a message is; the preview depends on it. */
export type AttachmentKind = "image" | "video" | "text" | "markdown";

/** A file attached to a message, without its content (Api.attachment). */
export interface Attachment {
  id: number;
  name: string;
  kind: AttachmentKind;
  /** The Content-Type the server serves it with. */
  type: string;
  size: number;
  /** Pixel size of an image or video, as the uploader measured it. */
  width?: number;
  height?: number;
  /** Whether a video has a still picture (Api.attachmentPoster). */
  poster?: boolean;
}

export type ChannelKind = "text" | "voice";

export interface Channel {
  id: number;
  kind: ChannelKind;
  name: string;
  position: number;
  /** Where new accounts arrive; cannot be deleted. */
  landing: boolean;
  /** A direct-message channel of two members (the user and peer). */
  direct: boolean;
  /** Voice: most participants admitted by joining; 0: none. Missing: server before 0.6. */
  user_limit?: number;
  /** Direct messages: the other member; null if that account was removed. */
  peer?: { id: number; display_name: string; avatar_version: number | null } | null;
  /** Newest message (0: none) and how far the user has read. */
  last_message_id?: number;
  last_read_id?: number;
  /** Others' messages after the read marker, at most 100 (shown as "99+"). */
  unread_count?: number;
  /** What the user may do here: role permissions after the channel's overrides. */
  permissions?: Permission[];
  /** The default role cannot see it: shown with a lock. */
  private?: boolean;
  /** Admins only: permissions as a plain member. */
  member_permissions?: Permission[];
  /** Revision of the message of the day (0: none) and the newest the user has seen. */
  motd_rev?: number;
  motd_seen_rev?: number;
}

/** A channel's message of the day: plain in the landing channel, else ciphertext. */
export interface Motd {
  rev: number;
  author: MessageAuthor | null;
  updated_at: string;
  key_version?: number;
  text?: string;
  body?: string;
  /** Shown until acknowledged (older servers; dismiss is exact). */
  require_ack?: boolean;
  /** Missing: server before 0.6. */
  dismiss?: MotdDismiss;
  /** Banner colour; missing: brass. */
  tone?: MotdTone;
}

/** When a message of the day goes: once shown, once confirmed, never. */
export type MotdDismiss = "auto" | "ack" | "never";
/** Banner colour of a message of the day; none: plain, no bar. */
export type MotdTone = "brass" | "live" | "pulse" | "none";

/** Running minutes of a voice channel (#120). */
export interface MinutesInfo {
  id: number;
  channel_id: number;
  /** null once the account is gone. */
  started_by: MessageAuthor | null;
  started_at: string;
}

/** A channel's minutes template, encrypted (base64 body). */
export interface MinutesTemplateStored {
  id: number;
  author: number;
  key_version: number;
  body: string;
}

/** One encrypted Yjs update of the minutes (base64 body). */
export interface MinutesUpdate {
  id: number;
  author: number;
  key_version: number;
  body: string;
}

export type Permission =
  | "admin"
  | "manage_channels"
  | "view_channel"
  | "send_messages"
  | "connect"
  | "speak"
  | "screen_share"
  | "moderate"
  | "attach_files"
  | "camera";

/** All permissions, in the order the server numbers them. */
export const permissions: readonly Permission[] = [
  "admin",
  "manage_channels",
  "view_channel",
  "send_messages",
  "connect",
  "speak",
  "screen_share",
  "moderate",
  "attach_files",
  "camera",
];

/** The permissions a channel override may grant or take away. */
const channelPermissions: readonly Permission[] = [
  "view_channel",
  "send_messages",
  "connect",
  "speak",
  "screen_share",
  "moderate",
  "attach_files",
  "camera",
];

/** Override flags for voice channels only. */
const voicePermissions: readonly Permission[] = ["connect", "speak", "screen_share", "camera"];

/** Override flags for a channel kind. */
export function permissionsFor(kind: ChannelKind): readonly Permission[] {
  return kind === "voice" ? channelPermissions : channelPermissions.filter((p) => !voicePermissions.includes(p));
}

export interface Role {
  id: number;
  name: string;
  /** As stored; "admin" is not expanded. */
  permissions: Permission[];
  position: number;
  /** New members get this role; it cannot be deleted. */
  is_default: boolean;
  members: number;
  /** The name is shown next to holders' names. Missing: server before 0.6. */
  title?: boolean;
}

/** What a channel grants (allow) or takes away (deny) from a role. */
export interface ChannelOverride {
  role_id: number;
  allow: Permission[];
  deny: Permission[];
}

export interface Me {
  user: User;
  permissions: Permission[];
  /** Admins only: what they could do as a plain member (outside the administration mode). */
  member_permissions?: Permission[];
  /** The server's owner (docs/dogan.md). */
  server_owner?: boolean;
}

/** Where the server stands with Dogan (owner only, docs/dogan.md). */
export type DoganState =
  | "off"
  | "undecided"
  | "declined"
  | "no_address"
  | "joining"
  | "reporting"
  | "failing"
  | "leaving";

export interface DoganInfo {
  /** false: PALAVER_DOGAN_URL=off, nothing to decide. */
  available: boolean;
  state: DoganState;
  consent_at: string | null;
  dogan_url?: string;
  public_url?: string;
  /** palaverd.env enrolls the server (the operator's consent). */
  configured: boolean;
  /** The version of the consent text the server records. */
  text: number;
  /** After switching off: Dogan confirmed it deleted everything. */
  deleted?: boolean;
  /** On Dogan's public list of outposts (a second consent). */
  listed: boolean;
  listed_at: string | null;
  /** The version of the listing text the server records. */
  listing_text: number;
  /** Live counts released by the owner. */
  share: DoganShare;
}

/** Which live counts leave the server for Dogan and its public list. */
export interface DoganShare {
  accounts: boolean;
  online: boolean;
  voice: boolean;
  streams: boolean;
}

export interface SessionResponse {
  token: string;
  user: User;
}

export interface VoiceJoin {
  url: string;
  token: string;
}

export interface Invite {
  code: string;
  expires_at: string;
}

/** Who made an invite; null: the command line (`palaverd invite`). */
export type InviteCreator = { id: number; display_name: string } | null;

/** An open member invite, without its code. */
export interface OpenInvite {
  id: number;
  role: { id: number; name: string };
  bot: boolean;
  created_by: InviteCreator;
  uses: number;
  max_uses: number;
  expires_at: string;
  created_at: string;
}

/** An open guest invite, without its code. */
export interface OpenGuestInvite {
  id: number;
  channel: { id: number; kind: "voice"; name: string };
  speak: boolean;
  screen_share: boolean;
  /** Missing: server before 0.5.0. */
  camera?: boolean;
  created_by: InviteCreator;
  uses: number;
  max_uses: number;
  expires_at: string;
  created_at: string;
}

/** A guest in a voice channel (#170): voice only, no account. */
export interface Guest {
  id: number;
  display_name: string;
  voice: MemberVoice;
}

/** The own guest session, for the guest view. */
export interface GuestInfo {
  id: number;
  display_name: string;
  server_name: string;
  channel: { id: number; kind: ChannelKind; name: string };
  speak: boolean;
  screen_share: boolean;
  /** Missing: server before 0.5.0. */
  camera?: boolean;
  expires_at: string;
}

export interface GuestSession {
  token: string;
  guest: GuestInfo;
}

/** "invisible" only ever describes the user themselves; others see "offline". */
export type Presence = "online" | "idle" | "dnd" | "invisible" | "offline";

/** Max status line length, in characters (server: maxStatusTextLen). */
export const statusTextMax = 128;

/** The title others see; undefined: none or hidden. */
export function shownTitle(m: { title?: string; title_hidden?: boolean }): string | undefined {
  return m.title_hidden || m.title === "" ? undefined : m.title;
}

/** Characters of a title next to a name (server: maxTitleLen). */
export const titleMax = 32;
/** Longest display name, as the server allows (server/internal/api/accounts.go). */
export const displayNameMax = 32;

/** A user as others see them in the member list (GET /api/members). */
export interface Member {
  id: number;
  /** Login name; admins and own account only. */
  username?: string;
  display_name: string;
  avatar_version: number | null;
  status: Presence;
  /** The member's own status line; empty: none. */
  status_text: string;
  role_ids: number[];
  /** A bot account, shown with a badge. */
  bot: boolean;
  /** Shown next to the name: given by an admin, else a role's name; missing: none. */
  title?: string;
  /** title is a role's name, none given. */
  title_from_role?: boolean;
  /** The member hides the title: shown only where admins edit it. */
  title_hidden?: boolean;
  /** The game being played; missing: none. */
  activity?: string;
  /** The voice channel the member is in; null: none. */
  voice: MemberVoice | null;
}

/** Someone's state in a voice channel; server_muted: a moderator muted them. */
export interface MemberVoice {
  channel_id: number;
  muted: boolean;
  sharing: boolean;
  /** Missing: server before 0.5.0. */
  camera?: boolean;
  server_muted: boolean;
}

/** The server picture's version, for everyone (GET /api/server). */
export interface ServerStats {
  /** Changes with every new server picture; null means none. */
  icon_version: number | null;
}

/** Figures from the server's database, for admins only. */
export interface AdminServerStats extends ServerStats {
  database_version: string;
  last_migration: string;
  migrated_at: string | null;
  users: number;
  text_channels: number;
  voice_channels: number;
  active_sessions: number;
  pending_users: number;
}

export function isAdminStats(stats: ServerStats): stats is AdminServerStats {
  return "database_version" in stats;
}

/** The rules the server enforces. */
export interface ServerLimits {
  username_min: number;
  username_max: number;
  display_name_max: number;
  status_text_max: number;
  password_min: number;
  password_max: number;
  channel_name_max: number;
  invite_max_uses: number;
  invite_max_hours: number;
  session_days: number;
  picture_max_bytes: number;
  picture_min_side: number;
  picture_max_side: number;
  picture_stored_side: number;
  icon_max_side: number;
  server_name_max: number;
  /** Absent on servers older than the subtitle. */
  server_subtitle_max?: number;
  sound_max_bytes: number;
  sound_max_ms: number;
  file_max_bytes: number;
  files_per_message: number;
}

/** The AFK channel (null: none) and the minutes without input before moving there. */
export interface AfkSetting {
  channel_id: number | null;
  minutes: number;
}

/** Bounds of AfkSetting.minutes (server/internal/api/server.go). */
export const afkMinutes = { min: 15, max: 60 } as const;

/** GET /api/registration. */
export interface RegistrationRules {
  /** Sign-up without an invite. */
  open: boolean;
  landing: string;
  /** Privacy policy every sign-up has to accept; absent: none. */
  privacy_url?: string;
  /** Legal notice of the server; absent: none. */
  imprint_url?: string;
}

/** GET /api/server; fields depend on the caller's status. */
export interface ServerInfo {
  /** Set by an admin; shown where the app name would stand. */
  name: string;
  /** Line under the name, e.g. the branch of an organisation; "" or absent (older servers) when unset. */
  subtitle?: string;
  /** How the sidebar head shows the server (ServerHead's templates). */
  header: string;
  server_time: string;
  open_registration: boolean;
  stats: ServerStats | AdminServerStats;
  limits: ServerLimits;
  version?: string;
  go_version?: string;
  os?: string;
  arch?: string;
  livekit_url?: string;
  started_at?: string;
  /** Members only: AFK setting and voice timeout. */
  afk?: AfkSetting;
  voice_timeout_minutes?: number;
}

/** A ringing 1:1 call in a direct-message channel (GET /api/calls). */
export interface DirectCall {
  channel_id: number;
  caller_id: number;
  callee_id: number;
  /** The caller asked for video. */
  video: boolean;
  started_at: string;
  expires_at: string;
}

/** The events that can have a sound, as the server knows them (sound.Events). */
export const soundEvents = [
  "voice-join",
  "voice-leave",
  "member-join",
  "member-leave",
  "mute",
  "unmute",
  "deafen",
  "undeafen",
  "ptt-on",
  "ptt-off",
  "share-start",
  "share-stop",
  "share-leave",
  "stream-start",
  "stream-stop",
  "message",
  "mention",
  "disconnected",
  "reconnected",
  "server-connected",
  "server-disconnected",
  "terminated",
  "call-ring",
  "call-dial",
] as const;

export type SoundEvent = (typeof soundEvents)[number];

/** An uploaded sound without its data. */
export interface SoundInfo {
  event: SoundEvent;
  version: number;
  size: number;
}

/** The least severity of log records to list. */
export type LogLevel = "info" | "warn" | "error";

/** One record of palaverd's log. */
export interface LogEntry {
  seq: number;
  time: string;
  /** INFO, WARN, ERROR (DEBUG is not kept). */
  level: string;
  message: string;
  attrs: Record<string, string>;
}

/** GET /api/server/log: what the server keeps in memory since its start. */
export interface ServerLog {
  capacity: number;
  entries: LogEntry[];
}

/** One entry of the audit log (docs/audit.md): who changed what, metadata only. */
export interface AuditEntry {
  id: number;
  at: string;
  /** null: no signed-in actor, or account gone. */
  actor_id: number | null;
  /** The display name at the time. */
  actor_name: string | null;
  action: string;
  /** user, role, channel, message, attachment, sound, invite, server. */
  target_type: string | null;
  target_id: number | null;
  target_name: string | null;
  channel_id: number | null;
  /** null for direct messages (details.direct) and entries without a channel. */
  channel_name: string | null;
  details: Record<string, unknown> | null;
  ip: string | null;
}

/** GET /api/server/audit: one page, newest first, with the known actions. */
export interface AuditPage {
  entries: AuditEntry[];
  actions: string[];
  retention_days: number;
}

/** Which audit entries to list: older than before (an entry ID), one action, one actor. */
export interface AuditQuery {
  before?: number | undefined;
  limit?: number | undefined;
  action?: string | undefined;
  actor?: number | undefined;
}
