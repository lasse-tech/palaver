// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Client for the Palaver app server's HTTP API (see server/README).

import { trustedLanding } from "./landing";
import type {
  User,
  KeysPayload,
  MessageContent,
  ReactionContent,
  Reaction,
  Message,
  Attachment,
  ChannelKind,
  Channel,
  DirectCall,
  Motd,
  MinutesInfo,
  MinutesTemplateStored,
  MinutesUpdate,
  Permission,
  Role,
  ChannelOverride,
  Me,
  DoganInfo,
  DoganShare,
  SessionResponse,
  VoiceJoin,
  Invite,
  OpenInvite,
  OpenGuestInvite,
  Guest,
  GuestSession,
  GuestInfo,
  Presence,
  Member,
  AfkSetting,
  ServerInfo,
  RegistrationRules,
  SoundEvent,
  SoundInfo,
  LogLevel,
  ServerLog,
  AuditPage,
  AuditQuery,
  MotdDismiss,
  MotdTone,
} from "./api-types";

export * from "./api-types";

/** A channel with `landing` as this device trusts it. */
function trusted(server: string, c: Channel): Channel {
  return c.landing && !trustedLanding(server, c) ? { ...c, landing: false } : c;
}

/** Account or member without status_text (servers before migration 0022). */
type WithoutStatusText<T extends { status_text: string }> = Omit<T, "status_text"> & { status_text?: string };

/** Missing status_text: empty status line. */
function withStatusText<T extends { status_text: string }>(x: WithoutStatusText<T>): T {
  return { ...x, status_text: x.status_text ?? "" } as T;
}

/** An error reported by the server (`{"error": code}`) or the network. */
export class ApiError extends Error {
  constructor(
    readonly code: string,
    readonly status: number,
  ) {
    super(code);
    this.name = "ApiError";
  }
}

function errorOf(data: unknown, status: number): ApiError {
  const code =
    typeof data === "object" && data !== null && "error" in data && typeof data.error === "string"
      ? data.error
      : "internal";
  return new ApiError(code, status);
}

/** Normalizes user input like "chat.example.org" to "https://chat.example.org". */
export function normalizeServer(input: string): string {
  let s = input.trim().replace(/\/+$/, "");
  if (!/^https?:\/\//i.test(s)) s = `https://${s}`;
  // Plain http only on this machine (development); elsewhere token and keys would travel in clear text.
  const plain = /^http:\/\/(\[[^\]]+\]|[^/:]+)/i.exec(s);
  if (plain?.[1] && !/^(localhost|127(\.\d{1,3}){3}|\[::1\])$/i.test(plain[1])) s = `https://${s.slice("http://".length)}`;
  return s;
}

/** Host name of a server or LiveKit URL. */
export function hostOf(url: string): string {
  return new URL(url).hostname;
}

export class Api {
  constructor(
    readonly server: string,
    private readonly token: string | null = null,
  ) {}

  withToken(token: string): Api {
    return new Api(this.server, token);
  }

  /** Opens the server push connection (GET /api/events); signs in with the first message. */
  openEvents(): WebSocket {
    const socket = new WebSocket(`${this.server.replace(/^http/, "ws")}/api/events`);
    const token = this.token;
    socket.addEventListener("open", () => {
      socket.send(JSON.stringify({ type: "auth", token }));
    });
    return socket;
  }

  /** Sends a request; a Blob body goes out as is, anything else as JSON. */
  private async send(method: string, path: string, body?: unknown): Promise<Response> {
    const headers: Record<string, string> = {};
    let payload: BodyInit | null = null;
    if (body instanceof Blob) {
      headers["Content-Type"] = body.type || "application/octet-stream";
      payload = body;
    } else if (body !== undefined) {
      headers["Content-Type"] = "application/json";
      payload = JSON.stringify(body);
    }
    if (this.token) headers.Authorization = `Bearer ${this.token}`;
    try {
      return await fetch(`${this.server}/api${path}`, { method, headers, body: payload });
    } catch {
      throw new ApiError("network", 0);
    }
  }

  private async request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const res = await this.send(method, path, body);
    if (res.status === 204) return undefined as T;
    let data: unknown;
    try {
      data = await res.json();
    } catch {
      // Proxy rejected an oversize body with an HTML page.
      throw new ApiError(res.status === 413 ? "request_too_large" : "bad_response", res.status);
    }
    if (!res.ok) throw errorOf(data, res.status);
    return data as T;
  }

  login(username: string, password: string): Promise<SessionResponse> {
    return this.request("POST", "/login", { username, password });
  }

  /** Registers with the derived login secret and the key material. */
  register(
    invite: string,
    username: string,
    displayName: string,
    authKey: string,
    keys: KeysPayload,
    privacyAccepted: boolean,
  ): Promise<SessionResponse> {
    return this.request("POST", "/register", {
      invite,
      username,
      display_name: displayName,
      password: authKey,
      privacy_accepted: privacyAccepted,
      ...keys,
    });
  }

  /** Opens a QR sign-in for this device (docs/e2ee.md, "Signing in another device"). */
  createDeviceLink(): Promise<{ id: string; secret: string }> {
    return this.request("POST", "/device-links");
  }

  /** Signs the caller in on a link's device, handing it the sealed identity (base64). */
  approveDeviceLink(id: string, sealed: string): Promise<void> {
    return this.request("POST", `/device-links/${encodeURIComponent(id)}/approve`, { sealed });
  }

  /** Drops a link the caller approved and nobody claimed. */
  cancelDeviceLink(id: string): Promise<void> {
    return this.request("DELETE", `/device-links/${encodeURIComponent(id)}`);
  }

  /** Waits for the approval; null: not yet, ask again. */
  async claimDeviceLink(id: string, secret: string): Promise<(SessionResponse & { sealed: string }) | null> {
    const res = await this.send("POST", `/device-links/${encodeURIComponent(id)}/claim`, { secret });
    if (res.status === 202) return null;
    let data: unknown;
    try {
      data = await res.json();
    } catch {
      throw new ApiError("bad_response", res.status);
    }
    if (!res.ok) throw errorOf(data, res.status);
    return data as SessionResponse & { sealed: string };
  }

  /** The account's scrypt salt (base64). */
  loginParams(username: string): Promise<{ salt: string }> {
    return this.request("POST", "/login/params", { username });
  }

  myKeys(): Promise<{ public_key: string | null; wrapped_private_key: string | null }> {
    return this.request("GET", "/me/keys");
  }

  recoveryParams(username: string): Promise<{ codes: { id: number; wrapped_private_key: string }[] }> {
    return this.request("POST", "/recovery/params", { username });
  }

  recover(req: {
    username: string;
    code_id: number;
    verifier: string;
    salt: string;
    auth_key: string;
    wrapped_private_key: string;
  }): Promise<SessionResponse> {
    return this.request("POST", "/recovery", req);
  }

  /** The channel's keys sealed to the caller; `sealed_by` and `signature` (version 3) let the client check the sealer. */
  channelKeys(
    channel: number,
  ): Promise<{ version: number; sealed: string; sealed_by?: number | null; signature?: string | null }[]> {
    return this.request("GET", `/channels/${String(channel)}/keys`);
  }

  /** Members lacking the channel's newest key or key `version`; `rotate`: a new version is due. */
  missingChannelKeys(
    channel: number,
    version?: number,
  ): Promise<{
    version: number;
    rotate: boolean;
    /** The caller lacks the newest key long enough to create the next version (servers before 0.3.3: absent). */
    supersede?: boolean;
    /** identity_binding: the member's signature over public_key (version 3); null until published. */
    recipients: { user_id: number; public_key: string; identity_binding?: string | null }[];
  }> {
    const query = version === undefined ? "" : `?version=${String(version)}`;
    return this.request("GET", `/channels/${String(channel)}/keys/missing${query}`);
  }

  /** Publishes the caller's Ed25519 public key (set once). */
  setSigningKey(signingKey: string): Promise<void> {
    return this.request("PUT", "/me/signing-key", { signing_key: signingKey });
  }

  /** Publishes the own signature over the own X25519 public key (version 3), once. */
  setIdentityBinding(binding: string): Promise<void> {
    return this.request("PUT", "/me/identity-binding", { identity_binding: binding });
  }

  /** The members' Ed25519 public keys, to check signatures. */
  signingKeys(): Promise<{ user_id: number; signing_key: string }[]> {
    return this.request("GET", "/signing-keys");
  }

  /** New password: new login secret and re-wrapped identity; other sessions end. */
  changePassword(req: {
    current_auth_key: string;
    salt: string;
    auth_key: string;
    wrapped_private_key: string;
  }): Promise<void> {
    return this.request("POST", "/me/password", req);
  }

  /** Deletes the own account for good, optionally with all own messages. */
  deleteMe(authKey: string, deleteMessages: boolean): Promise<void> {
    return this.request("DELETE", "/me", { auth_key: authKey, delete_messages: deleteMessages });
  }

  /** Replaces all backup keys with new ones. */
  replaceBackupKeys(authKey: string, recovery: KeysPayload["recovery"]): Promise<void> {
    return this.request("PUT", "/me/backup-keys", { auth_key: authKey, recovery });
  }

  addChannelKeys(
    channel: number,
    version: number,
    keys: { user_id: number; sealed: string; signature: string }[],
  ): Promise<void> {
    return this.request("POST", `/channels/${String(channel)}/keys`, { version, keys });
  }

  /** Drops the own key of a version that does not open here, so members seal it again. */
  dropChannelKey(channel: number, version: number): Promise<void> {
    return this.request("DELETE", `/channels/${String(channel)}/keys/${String(version)}`);
  }

  /** The newest messages before `before`, or all changes after revision `sinceRev`. */
  messages(channel: number, opts: { before?: number; sinceRev?: number; limit?: number } = {}): Promise<Message[]> {
    const q = new URLSearchParams();
    if (opts.before) q.set("before", String(opts.before));
    if (opts.sinceRev !== undefined) q.set("since_rev", String(opts.sinceRev));
    if (opts.limit) q.set("limit", String(opts.limit));
    const query = q.size > 0 ? `?${q.toString()}` : "";
    return this.request("GET", `/channels/${String(channel)}/messages${query}`);
  }

  /** Posts a message, as a reply to `replyTo` if given. */
  postMessage(channel: number, message: MessageContent, replyTo?: number, attachments?: number[]): Promise<Message> {
    return this.request("POST", `/channels/${String(channel)}/messages`, {
      ...message,
      reply_to: replyTo,
      attachments: attachments?.length ? attachments : undefined,
    });
  }

  /** Uploads a file for the next message, progress 0..1; width/height: pixel size of an image or video. */
  uploadAttachment(
    channel: number,
    file: Blob,
    name: string,
    size: { width: number; height: number } | null,
    onProgress: (fraction: number) => void,
    signal?: AbortSignal,
  ): Promise<Attachment> {
    const q = new URLSearchParams({ name });
    if (size) {
      q.set("width", String(size.width));
      q.set("height", String(size.height));
    }
    const url = `${this.server}/api/channels/${String(channel)}/attachments?${q.toString()}`;
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open("POST", url);
      if (this.token) xhr.setRequestHeader("Authorization", `Bearer ${this.token}`);
      xhr.setRequestHeader("Content-Type", "application/octet-stream");
      xhr.upload.onprogress = (e) => {
        if (e.lengthComputable) onProgress(e.loaded / e.total);
      };
      xhr.onload = () => {
        let data: unknown;
        try {
          data = JSON.parse(xhr.responseText);
        } catch {
          // Not palaverd's JSON: refused by a proxy.
          reject(new ApiError(xhr.status === 413 ? "request_too_large" : "bad_response", xhr.status));
          return;
        }
        if (xhr.status >= 200 && xhr.status < 300) resolve(data as Attachment);
        else reject(errorOf(data, xhr.status));
      };
      xhr.onerror = () => {
        reject(new ApiError("network", 0));
      };
      xhr.onabort = () => {
        reject(new ApiError("aborted", 0));
      };
      signal?.addEventListener("abort", () => {
        xhr.abort();
      });
      xhr.send(file);
    });
  }

  /** Copies a visible file into another channel as a pending upload (forwarding). */
  copyAttachment(toChannel: number, fromChannel: number, id: number): Promise<Attachment> {
    return this.request("POST", `/channels/${String(toChannel)}/attachments/copy`, {
      channel_id: fromChannel,
      attachment_id: id,
    });
  }

  /** Fetches an attached file whole. */
  attachment(channel: number, id: number): Promise<Blob> {
    return this.fetchBlob(`/channels/${String(channel)}/attachments/${String(id)}`);
  }

  /** Stores the still picture (JPEG or WebP) of an uploaded video that waits for its message. */
  setAttachmentPoster(channel: number, id: number, poster: Blob): Promise<void> {
    return this.request("PUT", `/channels/${String(channel)}/attachments/${String(id)}/poster`, poster);
  }

  /** Fetches the still picture of a video. */
  attachmentPoster(channel: number, id: number): Promise<Blob> {
    return this.fetchBlob(`/channels/${String(channel)}/attachments/${String(id)}/poster`);
  }

  /** Fetches the first bytes of an attached file (text previews). */
  async attachmentHead(channel: number, id: number, bytes: number): Promise<Blob> {
    const headers: Record<string, string> = { Range: `bytes=0-${String(bytes - 1)}` };
    if (this.token) headers.Authorization = `Bearer ${this.token}`;
    let res: Response;
    try {
      res = await fetch(`${this.server}/api/channels/${String(channel)}/attachments/${String(id)}`, { headers });
    } catch {
      throw new ApiError("network", 0);
    }
    if (!res.ok) throw new ApiError(res.status === 404 ? "not_found" : "bad_response", res.status);
    return res.blob();
  }

  editMessage(channel: number, id: number, message: MessageContent): Promise<Message> {
    return this.request("PATCH", `/channels/${String(channel)}/messages/${String(id)}`, message);
  }

  deleteMessage(channel: number, id: number): Promise<void> {
    return this.request("DELETE", `/channels/${String(channel)}/messages/${String(id)}`);
  }

  addReaction(channel: number, message: number, reaction: ReactionContent): Promise<Reaction> {
    return this.request("POST", `/channels/${String(channel)}/messages/${String(message)}/reactions`, reaction);
  }

  removeReaction(channel: number, message: number, reaction: number): Promise<void> {
    return this.request(
      "DELETE",
      `/channels/${String(channel)}/messages/${String(message)}/reactions/${String(reaction)}`,
    );
  }

  /** Moves the read marker of a channel forward. */
  markRead(channel: number, messageId: number): Promise<void> {
    return this.request("PUT", `/channels/${String(channel)}/read`, { message_id: messageId });
  }

  /** The channel's message of the day, or null. */
  motd(channel: number): Promise<Motd | null> {
    return this.request("GET", `/channels/${String(channel)}/motd`);
  }

  /** Sets the message of the day (admins); the same content shapes as a message. */
  setMotd(channel: number, motd: MessageContent, dismiss: MotdDismiss, tone: MotdTone): Promise<Motd> {
    return this.request("PUT", `/channels/${String(channel)}/motd`, {
      ...motd,
      require_ack: dismiss !== "auto",
      dismiss,
      tone,
    });
  }

  clearMotd(channel: number): Promise<void> {
    return this.request("DELETE", `/channels/${String(channel)}/motd`);
  }

  /** Records that the user has seen a revision of the message of the day. */
  motdSeen(channel: number, rev: number): Promise<void> {
    return this.request("PUT", `/channels/${String(channel)}/motd/seen`, { rev });
  }

  /** The voice channel's running minutes, or null. */
  minutes(channel: number): Promise<MinutesInfo | null> {
    return this.request("GET", `/channels/${String(channel)}/minutes`);
  }

  /** Starts empty minutes; the template follows as the first update. */
  startMinutes(channel: number): Promise<MinutesInfo> {
    return this.request("POST", `/channels/${String(channel)}/minutes`);
  }

  /** Updates after the given id, oldest first; a full page: more may follow. */
  minutesUpdates(channel: number, minutes: number, after: number): Promise<MinutesUpdate[]> {
    return this.request("GET", `/channels/${String(channel)}/minutes/${String(minutes)}/updates?after=${String(after)}`);
  }

  addMinutesUpdate(channel: number, minutes: number, keyVersion: number, body: Uint8Array<ArrayBuffer>): Promise<{ id: number }> {
    return this.request(
      "POST",
      `/channels/${String(channel)}/minutes/${String(minutes)}/updates?key_version=${String(keyVersion)}`,
      new Blob([body]),
    );
  }

  /** Replaces the updates up to upto with one holding them all. */
  compactMinutes(channel: number, minutes: number, upto: number, keyVersion: number, body: Uint8Array<ArrayBuffer>): Promise<{ id: number }> {
    return this.request(
      "POST",
      `/channels/${String(channel)}/minutes/${String(minutes)}/compact?upto=${String(upto)}&key_version=${String(keyVersion)}`,
      new Blob([body]),
    );
  }

  /** The voice channel's minutes templates, oldest first. */
  minutesTemplates(channel: number): Promise<MinutesTemplateStored[]> {
    return this.request("GET", `/channels/${String(channel)}/minutes/templates`);
  }

  addMinutesTemplate(channel: number, keyVersion: number, body: string): Promise<MinutesTemplateStored> {
    return this.request("POST", `/channels/${String(channel)}/minutes/templates`, { key_version: keyVersion, body });
  }

  updateMinutesTemplate(channel: number, id: number, keyVersion: number, body: string): Promise<void> {
    return this.request("PUT", `/channels/${String(channel)}/minutes/templates/${String(id)}`, { key_version: keyVersion, body });
  }

  deleteMinutesTemplate(channel: number, id: number): Promise<void> {
    return this.request("DELETE", `/channels/${String(channel)}/minutes/templates/${String(id)}`);
  }

  endMinutes(channel: number, minutes: number): Promise<void> {
    return this.request("DELETE", `/channels/${String(channel)}/minutes/${String(minutes)}`);
  }

  /** The server's sign-up rules. */
  registration(): Promise<RegistrationRules> {
    return this.request("GET", "/registration");
  }

  /** Whether a registration with these names and invite would go through (before any keys are made). */
  checkRegistration(invite: string, username: string, displayName: string, privacyAccepted: boolean): Promise<void> {
    return this.request("POST", "/register/check", {
      invite,
      username,
      display_name: displayName,
      privacy_accepted: privacyAccepted,
    });
  }

  /** A free username that follows the rules, derived from a display name. */
  suggestUsername(displayName: string, invite: string): Promise<{ username: string }> {
    return this.request("POST", "/register/username", { display_name: displayName, invite });
  }

  logout(): Promise<void> {
    return this.request("POST", "/logout");
  }

  async me(): Promise<Me> {
    const me = await this.request<Omit<Me, "user"> & { user: WithoutStatusText<User> }>("GET", "/me");
    return { ...me, user: withStatusText(me.user) };
  }

  /** The visible channels; `landing` only where this device trusts it (lib/landing.ts). */
  async channels(): Promise<Channel[]> {
    return (await this.request<Channel[]>("GET", "/channels")).map((c) => trusted(this.server, c));
  }

  /** Remembers the text channel the user has open. */
  setLastChannel(id: number): Promise<void> {
    return this.request("PUT", "/me/last-channel", { channel_id: id });
  }

  /** The server's AFK setting (admins). */
  setAfk(afk: AfkSetting): Promise<AfkSetting> {
    return this.request("PUT", "/server/afk", afk);
  }

  /** Picks how the sidebar head shows the server (admins). */
  setHeaderTemplate(template: string): Promise<{ template: string }> {
    return this.request("PUT", "/server/header", { template });
  }

  /** Reports the user's status; also the heartbeat. activity: the game being played (Bridge.currentGame). */
  setPresence(status: Presence, idle?: number, activity?: string): Promise<void> {
    return this.request("PUT", "/me/presence", { status, idle, activity });
  }

  /** All admitted accounts with status and voice channel. */
  async members(): Promise<Member[]> {
    const members = await this.request<WithoutStatusText<Member>[]>("GET", "/members");
    return members.map((m) => withStatusText<Member>(m));
  }

  /** Accounts waiting for an admin (admins only). */
  pendingUsers(): Promise<User[]> {
    return this.request("GET", "/users/pending");
  }

  approveUser(id: number): Promise<void> {
    return this.request("POST", `/users/${String(id)}/approve`);
  }

  rejectUser(id: number): Promise<void> {
    return this.request("POST", `/users/${String(id)}/reject`);
  }

  /** The direct-message channel with another member, created on first use. */
  async openDirect(userId: number): Promise<Channel> {
    return trusted(this.server, await this.request<Channel>("POST", "/direct", { user_id: userId }));
  }

  async createChannel(kind: ChannelKind, name: string, position: number): Promise<Channel> {
    return trusted(this.server, await this.request<Channel>("POST", "/channels", { kind, name, position }));
  }

  async renameChannel(channel: number, name: string): Promise<Channel> {
    return trusted(this.server, await this.request<Channel>("PATCH", `/channels/${String(channel)}`, { name }));
  }

  /** Voice channel user limit; 0: none. */
  async setUserLimit(channel: number, limit: number): Promise<Channel> {
    return trusted(this.server, await this.request<Channel>("PATCH", `/channels/${String(channel)}`, { user_limit: limit }));
  }

  /** Puts the visible channels of one kind in this order; hidden ones keep their places. */
  reorderChannels(kind: ChannelKind, ids: number[]): Promise<void> {
    return this.request("PUT", "/channels/order", { kind, ids });
  }

  deleteChannel(id: number): Promise<void> {
    return this.request("DELETE", `/channels/${String(id)}`);
  }

  joinVoice(id: number): Promise<VoiceJoin> {
    return this.request("POST", `/channels/${String(id)}/voice`);
  }

  /** Moderators: turn a member's microphone off in a voice channel (and keep it off), or allow it again. */
  muteInVoice(channel: number, user: number, muted: boolean): Promise<void> {
    return this.request("PUT", `/channels/${String(channel)}/voice/${String(user)}/mute`, { muted });
  }

  /** Moderators: move a member to another voice channel (moderate in both). */
  moveInVoice(channel: number, user: number, to: number): Promise<void> {
    return this.request("POST", `/channels/${String(channel)}/voice/${String(user)}/move`, { channel_id: to });
  }

  /** Moderators: disconnect a member from a voice channel. */
  kickFromVoice(channel: number, user: number): Promise<void> {
    return this.request("DELETE", `/channels/${String(channel)}/voice/${String(user)}`);
  }

  /** Guests in the voice channels the user can see (#170); servers without guests: none. */
  async guests(): Promise<Guest[]> {
    try {
      return await this.request<Guest[]>("GET", "/guests");
    } catch (err) {
      if (err instanceof ApiError && (err.status === 404 || err.code === "bad_response")) return [];
      throw err;
    }
  }

  /** Moderators: turn a guest's microphone off, or allow it again. */
  muteGuest(channel: number, guest: number, muted: boolean): Promise<void> {
    return this.request("PUT", `/channels/${String(channel)}/voice/guests/${String(guest)}/mute`, { muted });
  }

  /** Moderators: disconnect a guest; their guest access ends. */
  kickGuest(channel: number, guest: number): Promise<void> {
    return this.request("DELETE", `/channels/${String(channel)}/voice/guests/${String(guest)}`);
  }

  /** A guest invite for a voice channel (#170). */
  createGuestInvite(
    channel: number,
    speak: boolean,
    screenShare: boolean,
    camera: boolean,
    maxUses: number,
    validHours: number,
  ): Promise<Invite> {
    return this.request("POST", "/guest-invites", {
      channel_id: channel,
      speak,
      screen_share: screenShare,
      // Servers before 0.5.0 refuse the unknown field.
      ...(camera ? { camera } : {}),
      max_uses: maxUses,
      valid_hours: validHours,
    });
  }

  /** Enters as a guest with an invite code; the session's token goes into withToken. */
  joinAsGuest(code: string, displayName: string): Promise<GuestSession> {
    return this.request("POST", "/guest", { code, display_name: displayName });
  }

  /** The guest session of this token. */
  guestInfo(): Promise<GuestInfo> {
    return this.request("GET", "/guest");
  }

  /** A LiveKit join for the guest's voice channel. */
  guestVoice(): Promise<VoiceJoin> {
    return this.request("POST", "/guest/voice");
  }

  /** Ends the guest session. */
  leaveAsGuest(): Promise<void> {
    return this.request("DELETE", "/guest");
  }

  channelOverrides(channel: number): Promise<ChannelOverride[]> {
    return this.request("GET", `/channels/${String(channel)}/overrides`);
  }

  setChannelOverrides(channel: number, overrides: ChannelOverride[]): Promise<void> {
    return this.request("PUT", `/channels/${String(channel)}/overrides`, { overrides });
  }

  roles(): Promise<Role[]> {
    return this.request("GET", "/roles");
  }

  createRole(name: string, permissions: Permission[], position: number): Promise<Role> {
    return this.request("POST", "/roles", { name, permissions, position });
  }

  updateRole(
    id: number,
    changes: { name?: string; permissions?: Permission[]; position?: number; title?: boolean },
  ): Promise<void> {
    return this.request("PATCH", `/roles/${String(id)}`, changes);
  }

  deleteRole(id: number): Promise<void> {
    return this.request("DELETE", `/roles/${String(id)}`);
  }

  /** A bot's status line, set by an admin; "" clears it. */
  setBotStatusText(user: number, statusText: string): Promise<User> {
    return this.request("PUT", `/users/${String(user)}/status-text`, { status_text: statusText });
  }

  setUserTitle(user: number, title: string): Promise<User> {
    return this.request("PUT", `/users/${String(user)}/title`, { title });
  }

  setUserRoles(user: number, roleIds: number[]): Promise<void> {
    return this.request("PUT", `/users/${String(user)}/roles`, { role_ids: roleIds });
  }

  bannedUsers(): Promise<User[]> {
    return this.request("GET", "/users/banned");
  }

  banUser(id: number): Promise<void> {
    return this.request("POST", `/users/${String(id)}/ban`);
  }

  unbanUser(id: number): Promise<void> {
    return this.request("DELETE", `/users/${String(id)}/ban`);
  }

  /** Removes an account for good; its messages stay without author. */
  deleteUser(id: number): Promise<void> {
    return this.request("DELETE", `/users/${String(id)}`);
  }

  /** An invite for the role; bot: the accounts made with it are bots. */
  createInvite(role: string, maxUses: number, validHours: number, bot = false): Promise<Invite> {
    return this.request("POST", "/invites", { role, max_uses: maxUses, valid_hours: validHours, bot });
  }

  /** The usable member invites, newest first (admins). */
  invites(): Promise<OpenInvite[]> {
    return this.request("GET", "/invites");
  }

  /** Revokes a member invite. */
  revokeInvite(id: number): Promise<void> {
    return this.request("DELETE", `/invites/${String(id)}`);
  }

  /** The usable guest invites, newest first (admins). */
  guestInvites(): Promise<OpenGuestInvite[]> {
    return this.request("GET", "/guest-invites");
  }

  /** Revokes a guest invite; guests it admitted leave the call. */
  revokeGuestInvite(id: number): Promise<void> {
    return this.request("DELETE", `/guest-invites/${String(id)}`);
  }

  /** Uploads a profile picture (PNG or JPEG); returns the updated user. */
  async setAvatar(image: Blob): Promise<User> {
    return withStatusText<User>(await this.request<WithoutStatusText<User>>("PUT", "/me/avatar", image));
  }

  async deleteAvatar(): Promise<User> {
    return withStatusText<User>(await this.request<WithoutStatusText<User>>("DELETE", "/me/avatar"));
  }

  /** Sets the own status line; "" clears it. expiresAt: when it clears itself (null: it stays). */
  setStatusText(text: string, expiresAt: Date | null = null): Promise<User> {
    return this.request("PUT", "/me/status-text", { status_text: text, expires_at: expiresAt?.toISOString() ?? null });
  }

  /** Ringing 1:1 calls of the own account, incoming and outgoing; servers without calls: none. */
  async directCalls(): Promise<DirectCall[]> {
    try {
      return await this.request<DirectCall[]>("GET", "/calls");
    } catch (err) {
      if (err instanceof ApiError && (err.status === 404 || err.code === "bad_response")) return [];
      throw err;
    }
  }

  /** Rings the peer of a direct-message channel. */
  ring(channel: number, video: boolean): Promise<void> {
    return this.request("POST", `/channels/${String(channel)}/ring`, { video });
  }

  /** Stops the ringing: hang up before an answer, or decline. */
  stopRing(channel: number): Promise<void> {
    return this.request("DELETE", `/channels/${String(channel)}/ring`);
  }

  /** Hides or shows the own title; returns the updated user. */
  async setHideTitle(hide: boolean): Promise<User> {
    return withStatusText<User>(await this.request<WithoutStatusText<User>>("PUT", "/me/hide-title", { hide }));
  }

  /** Renames the own account (1–32 characters, unique); returns the updated user. */
  async setDisplayName(name: string): Promise<User> {
    return withStatusText<User>(await this.request<WithoutStatusText<User>>("PUT", "/me/display-name", { display_name: name }));
  }

  serverInfo(): Promise<ServerInfo> {
    return this.request("GET", "/server");
  }

  /** The newest records of palaverd's log, newest first (admins). */
  serverLog(level: LogLevel): Promise<ServerLog> {
    return this.request("GET", `/server/log?level=${level}`);
  }

  /** A page of the audit log, newest first (admins only). */
  auditLog(query: AuditQuery): Promise<AuditPage> {
    const params = new URLSearchParams();
    if (query.before !== undefined) params.set("before", String(query.before));
    if (query.limit !== undefined) params.set("limit", String(query.limit));
    if (query.action) params.set("action", query.action);
    if (query.actor !== undefined) params.set("actor", String(query.actor));
    const qs = params.toString();
    return this.request("GET", `/server/audit${qs ? `?${qs}` : ""}`);
  }

  /** Where the server stands with Dogan (owner only). */
  dogan(): Promise<DoganInfo> {
    return this.request("GET", "/server/dogan");
  }

  /** The owner's Dogan decision; text: consent text version seen, publicUrl: this client's address. */
  setDogan(agree: boolean, text: number, publicUrl: string): Promise<DoganInfo> {
    return this.request("PUT", "/server/dogan", { agree, text, public_url: publicUrl });
  }

  /** The owner's choice about Dogan's public list; text is the version of the listing text they saw. */
  setDoganListing(listed: boolean, text: number): Promise<DoganInfo> {
    return this.request("PUT", "/server/dogan/listing", { listed, text });
  }

  /** Which live counts the owner releases to Dogan and its public list. */
  setDoganShare(share: DoganShare): Promise<DoganInfo> {
    return this.request("PUT", "/server/dogan/share", share);
  }

  /** Renames the server (admins only). */
  setServerName(name: string): Promise<{ name: string; subtitle: string }> {
    return this.request("PATCH", "/server", { name });
  }

  /** Sets the line under the server name; "" removes it (admins only). */
  setServerSubtitle(subtitle: string): Promise<{ name: string; subtitle: string }> {
    return this.request("PATCH", "/server", { subtitle });
  }

  /** Uploads the server picture (admins only); returns the new version. */
  setServerIcon(image: Blob): Promise<{ icon_version: number | null }> {
    return this.request("PUT", "/server/icon", image);
  }

  deleteServerIcon(): Promise<{ icon_version: number | null }> {
    return this.request("DELETE", "/server/icon");
  }

  /** Fetches a user's profile picture (PNG). The version only busts caches. */
  avatar(userId: number, version: number): Promise<Blob> {
    return this.fetchBlob(`/users/${String(userId)}/avatar?v=${String(version)}`);
  }

  /** The uploaded event sounds (docs/sounds.md). */
  sounds(): Promise<SoundInfo[]> {
    return this.request("GET", "/sounds");
  }

  /** An event's sound (Ogg Opus); the version only busts caches. */
  sound(event: SoundEvent, version: number): Promise<Blob> {
    return this.fetchBlob(`/sounds/${event}?v=${String(version)}`);
  }

  /** Uploads an event's sound (admins). */
  setSound(event: SoundEvent, file: Blob): Promise<SoundInfo> {
    return this.request("PUT", `/sounds/${event}`, file);
  }

  /** Removes an event's sound (admins). */
  deleteSound(event: SoundEvent): Promise<void> {
    return this.request("DELETE", `/sounds/${event}`);
  }

  /** Fetches the server picture (PNG). */
  serverIcon(version: number): Promise<Blob> {
    return this.fetchBlob(`/server/icon?v=${String(version)}`);
  }

  private async fetchBlob(path: string): Promise<Blob> {
    const res = await this.send("GET", path);
    if (!res.ok) {
      let data: unknown = null;
      try {
        data = await res.json();
      } catch {
        // Not JSON: fall through to "internal".
      }
      throw errorOf(data, res.status);
    }
    return res.blob();
  }
}
