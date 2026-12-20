// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Identity, channel keys and members' signing keys (docs/e2ee.md). Version 3: a channel key is written with only if a
// member signed its slot, and is sealed only to members whose X25519 key their signing key vouches for (or, for
// accounts whose client predates version 3, the key first seen on this device).

import { SvelteMap } from "svelte/reactivity";

import { type Api, ApiError, type Channel } from "./api";
import {
  exportChannelKey,
  fromBase64,
  type Identity,
  newChannelKey,
  openChannelKey,
  sealChannelKey,
  type Signer,
  signerFor,
  signIdentityBinding,
  signKeySlot,
  toBase64,
  verifyIdentityBinding,
  verifyKeySlot,
} from "./e2ee";

/** Min interval between signing key fetches. */
const signingKeysMinAgeMs = 30_000;
/** Min interval between fetches when a needed signing key is unknown. */
const signingKeysRetryMs = 5_000;

/** A held channel key; verified: a member with a known signing key signed its slot (version 3). */
interface Held {
  key: CryptoKey;
  verified: boolean;
}

/** A member a channel key may be sealed to. */
interface Recipient {
  user_id: number;
  public_key: string;
  identity_binding?: string | null;
}

/** Known state of a member's signing key. */
export type AuthorKey =
  | { kind: "known"; key: Uint8Array<ArrayBuffer> }
  /** Differs from the pinned key. */
  | { kind: "changed" }
  | { kind: "unknown" };

/** One server's keys; the account's identity differs per server. */
export class Keyring {
  identity = $state<Identity | null>(null);
  /** Bumped when signing keys arrive. */
  signingKeysLoaded = $state(0);
  /** The signed-in account; recipient of its own key slots. */
  userId = 0;
  /** channel → version → key */
  private readonly keys = new SvelteMap<number, SvelteMap<number, Held>>();
  private signer: Promise<Signer> | null = null;
  private readonly signingKeys = new SvelteMap<number, AuthorKey>();
  private signingKeysAt = 0;

  constructor(private readonly api: Api) {}

  setIdentity(identity: Identity | null): void {
    this.identity = identity;
    this.keys.clear();
    this.signer = null;
    this.signingKeys.clear();
    this.signingKeysAt = 0;
  }

  /** Own signing key, derived once. */
  ownSigner(): Promise<Signer> {
    const identity = this.identity;
    if (!identity) return Promise.reject(new Error("no identity"));
    this.signer ??= signerFor(identity);
    return this.signer;
  }

  /** Publishes the own signing key, then the own signature over the X25519 key (version 3). */
  async publishSigningKey(): Promise<void> {
    const identity = this.identity;
    const signer = await this.ownSigner();
    await this.api.setSigningKey(toBase64(signer.publicKey));
    if (!identity || this.userId === 0) return;
    const binding = await signIdentityBinding(signer, this.userId, identity.publicKey);
    try {
      await this.api.setIdentityBinding(toBase64(binding));
    } catch (err) {
      // Servers before version 3 have no such route.
      if (!(err instanceof ApiError && (err.status === 404 || err.status === 405))) throw err;
    }
  }

  /** A member's signing key. */
  authorKey(userId: number): AuthorKey {
    return this.signingKeys.get(userId) ?? { kind: "unknown" };
  }

  /** Fetches signing keys (max every 30 s); pins the first key per member. */
  async loadSigningKeys(): Promise<void> {
    if (Date.now() - this.signingKeysAt < signingKeysMinAgeMs) return;
    await this.fetchSigningKeys();
  }

  /** Fetches signing keys if any of users is still unknown (at most every 5 s). */
  private async needSigningKeys(users: (number | null | undefined)[]): Promise<void> {
    if (!users.some((u) => typeof u === "number" && this.authorKey(u).kind === "unknown")) return;
    if (Date.now() - this.signingKeysAt < signingKeysRetryMs) return;
    await this.fetchSigningKeys();
  }

  private async fetchSigningKeys(): Promise<void> {
    this.signingKeysAt = Date.now();
    const pins = readPins(this.api.server);
    const listed = await this.api.signingKeys();
    for (const k of listed) {
      const pinned = pins[String(k.user_id)];
      if (pinned === undefined) pins[String(k.user_id)] = k.signing_key;
      this.signingKeys.set(
        k.user_id,
        pinned === undefined || pinned === k.signing_key
          ? { kind: "known", key: fromBase64(k.signing_key) }
          : { kind: "changed" },
      );
    }
    // Pinned, but the server stays silent: as good as changed, not "unchecked".
    for (const id of Object.keys(pins)) {
      if (!listed.some((k) => String(k.user_id) === id)) this.signingKeys.set(Number(id), { kind: "changed" });
    }
    writePins(this.api.server, pins);
    this.signingKeysLoaded++;
  }

  /** A held key of a channel and version, for reading. */
  key(channel: number, version: number): CryptoKey | undefined {
    return this.keys.get(channel)?.get(version)?.key;
  }

  /** The newest held key of a channel, verified or not. */
  private newest(channel: number): ({ version: number } & Held) | null {
    const versions = this.keys.get(channel);
    if (!versions || versions.size === 0) return null;
    const version = Math.max(...versions.keys());
    const held = versions.get(version);
    return held ? { version, ...held } : null;
  }

  /** The key to write with: the newest held version, if a member signed its slot. */
  current(channel: number): { version: number; key: CryptoKey } | null {
    const newest = this.newest(channel);
    return newest?.verified ? { version: newest.version, key: newest.key } : null;
  }

  /** Fetches and opens the channel's keys sealed to this identity and checks who sealed them. */
  async load(channel: number): Promise<void> {
    const identity = this.identity;
    if (!identity) return;
    const sealed = await this.api.channelKeys(channel);
    // Servers since version 3 always say who signed (null: nobody); once seen, silence is no longer trusted.
    if (sealed.some((s) => s.signature !== undefined)) markV3(this.api.server);
    const v3 = speaksV3(this.api.server);
    await this.needSigningKeys(sealed.map((s) => s.sealed_by));
    const versions = this.keys.get(channel) ?? new SvelteMap<number, Held>();
    for (const s of sealed) {
      if (versions.get(s.version)?.verified) continue;
      const bytes = fromBase64(s.sealed);
      let key: CryptoKey;
      try {
        key = await openChannelKey(bytes, identity, channel, s.version);
      } catch (err) {
        // Unopenable slot: drop it, members seal it again.
        console.warn("channel key does not open", channel, s.version, err);
        this.api.dropChannelKey(channel, s.version).catch((dropErr: unknown) => {
          console.warn("drop channel key", channel, s.version, dropErr);
        });
        continue;
      }
      const sealer = s.sealed_by == null ? null : this.authorKey(s.sealed_by);
      const verified =
        !v3 ||
        (sealer?.kind === "known" &&
          typeof s.signature === "string" &&
          (await verifyKeySlot(sealer.key, channel, s.version, this.userId, identity.publicKey, bytes, fromBase64(s.signature))));
      versions.set(s.version, { key, verified });
    }
    this.keys.set(channel, versions);
  }

  /** Loads the channel key, or creates version 1 if none exists. */
  async ensure(channel: Channel): Promise<void> {
    if (!this.identity || channel.landing) return;
    if (!this.current(channel.id)) await this.load(channel.id);
    if (this.current(channel.id)) return;
    const missing = await this.api.missingChannelKeys(channel.id);
    if (missing.version !== 0) {
      // Held, but no member signed it (a client before version 3, or the server): replace it with a signed one.
      if (this.newest(channel.id)?.version === missing.version) await this.rotate(channel.id, missing.version);
      // Key exists elsewhere; nobody sealed it to this member in time: replace it.
      else if (missing.supersede === true) await this.rotate(channel.id, missing.version);
      return;
    }
    const key = await newChannelKey();
    try {
      await this.sealFor(channel.id, 1, key, missing.recipients);
    } catch (err) {
      // Concurrent creation: use theirs.
      if (!(err instanceof ApiError && err.code === "key_version_conflict")) throw err;
    }
    await this.load(channel.id);
  }

  /** Rotates if requested and seals held keys for members lacking them; returns recipient count. */
  async share(channel: Channel): Promise<number> {
    if (!this.identity || channel.landing) return 0;
    let mine = this.newest(channel.id);
    if (!mine) return 0;
    let missing = await this.api.missingChannelKeys(channel.id);
    if (missing.version > mine.version) {
      await this.load(channel.id); // rotated elsewhere
      const reloaded = this.newest(channel.id);
      if (reloaded?.version !== missing.version) {
        // Left out of the newest version, or sealed garbage: replace it once the server allows.
        if (missing.supersede === true) await this.rotate(channel.id, missing.version);
        return 0;
      }
      mine = reloaded;
    }
    // Rotation due, or no member signed the newest key: a new, signed version.
    if (missing.version === mine.version && (missing.rotate || !mine.verified)) {
      await this.rotate(channel.id, mine.version);
      return 0;
    }
    if (missing.version !== mine.version || missing.recipients.length === 0) return 0;
    const recipients = missing.recipients;
    await this.sealFor(channel.id, mine.version, mine.key, recipients);
    // Older versions for new recipients.
    const older = [...(this.keys.get(channel.id)?.entries() ?? [])].filter(([v]) => v < mine.version);
    for (const [version, { key }] of older) {
      missing = await this.api.missingChannelKeys(channel.id, version);
      const wanted = missing.recipients.filter((r) => recipients.some((n) => n.user_id === r.user_id));
      if (wanted.length > 0) await this.sealFor(channel.id, version, key, wanted);
    }
    return recipients.length;
  }

  /** Creates the next key version for current members. */
  private async rotate(channel: number, current: number): Promise<void> {
    const next = current + 1;
    const { recipients } = await this.api.missingChannelKeys(channel, next);
    try {
      await this.sealFor(channel, next, await newChannelKey(), recipients);
    } catch (err) {
      // Concurrent rotation: use theirs.
      if (!(err instanceof ApiError && err.code === "key_version_conflict")) throw err;
    }
    await this.load(channel);
  }

  /** Seals and signs a key for the recipients this device trusts (`trusts`); the others are left out. */
  private async sealFor(channel: number, version: number, key: CryptoKey, recipients: Recipient[]): Promise<void> {
    const signer = await this.ownSigner();
    await this.needSigningKeys(recipients.filter((r) => r.identity_binding).map((r) => r.user_id));
    const trusted: Recipient[] = [];
    for (const r of recipients) {
      if (await this.trusts(r)) trusted.push(r);
      else console.warn("channel key not sealed to an unverified key", channel, version, r.user_id);
    }
    if (trusted.length === 0) return;
    const raw = await exportChannelKey(key);
    const sealed = await Promise.all(
      trusted.map(async (r) => {
        const recipientKey = fromBase64(r.public_key);
        const bytes = await sealChannelKey(raw, recipientKey, channel, version);
        return {
          user_id: r.user_id,
          sealed: toBase64(bytes),
          signature: toBase64(await signKeySlot(signer, channel, version, r.user_id, recipientKey, bytes)),
        };
      }),
    );
    await this.api.addChannelKeys(channel, version, sealed);
  }

  /**
   * Whether a channel key may be sealed to this X25519 key: the own one; one the member's pinned signing key vouches
   * for; or, for accounts that never published that (clients before version 3), the key first seen on this device.
   */
  private async trusts(r: Recipient): Promise<boolean> {
    const identity = this.identity;
    if (!identity) return false;
    if (r.user_id === this.userId) return r.public_key === toBase64(identity.publicKey);
    const pins = readRecipientPins(this.api.server);
    const pin = pins[String(r.user_id)];
    if (pin && pin.key !== r.public_key) return false;
    if (r.identity_binding) {
      const author = this.authorKey(r.user_id);
      if (author.kind !== "known") return false;
      const ok = await verifyIdentityBinding(author.key, r.user_id, fromBase64(r.public_key), fromBase64(r.identity_binding));
      if (!ok) return false;
      if (!pin?.bound) {
        pins[String(r.user_id)] = { key: r.public_key, bound: true };
        writeRecipientPins(this.api.server, pins);
      }
      return true;
    }
    // Once vouched for, never again without.
    if (pin?.bound) return false;
    if (!pin) {
      pins[String(r.user_id)] = { key: r.public_key, bound: false };
      writeRecipientPins(this.api.server, pins);
    }
    return true;
  }
}

/** Members' X25519 keys this device sealed to, per server; bound: vouched for by their signing key. */
type RecipientPins = Record<string, { key: string; bound: boolean }>;

function readRecipientPins(server: string): RecipientPins {
  try {
    const raw = localStorage.getItem(`palaver.recipient-keys.${server}`);
    return raw ? (JSON.parse(raw) as RecipientPins) : {};
  } catch {
    return {};
  }
}

function writeRecipientPins(server: string, pins: RecipientPins): void {
  try {
    localStorage.setItem(`palaver.recipient-keys.${server}`, JSON.stringify(pins));
  } catch (err) {
    console.warn("pin recipient keys", err);
  }
}

/** Whether the server was seen speaking version 3; from then on, missing slot signatures count as missing. */
function speaksV3(server: string): boolean {
  try {
    return localStorage.getItem(`palaver.e2ee-v3.${server}`) === "1";
  } catch {
    return false;
  }
}

function markV3(server: string): void {
  try {
    localStorage.setItem(`palaver.e2ee-v3.${server}`, "1");
  } catch (err) {
    console.warn("remember e2ee version", err);
  }
}

/** Pinned signing keys per server: user id → base64. */
function pinsKey(server: string): string {
  return `palaver.signing-keys.${server}`;
}

function readPins(server: string): Record<string, string> {
  try {
    const raw = localStorage.getItem(pinsKey(server));
    return raw ? (JSON.parse(raw) as Record<string, string>) : {};
  } catch {
    return {};
  }
}

function writePins(server: string, pins: Record<string, string>): void {
  try {
    localStorage.setItem(pinsKey(server), JSON.stringify(pins));
  } catch (err) {
    console.warn("pin signing keys", err);
  }
}

const keyrings = new SvelteMap<string, Keyring>();

/** Opens the keyring of a signed-in server and account; replaces an older one. */
export function openKeyring(api: Api, identity: Identity, userId: number): Keyring {
  const ring = new Keyring(api);
  ring.setIdentity(identity);
  ring.userId = userId;
  keyrings.set(api.server, ring);
  return ring;
}

/** Signed out: forgets the server's keys. */
export function closeKeyring(server: string): void {
  keyrings.get(server)?.setIdentity(null);
  keyrings.delete(server);
}

/** The keyring of the server `api` talks to; before the unlock an empty one without identity, which keeps nothing. */
export function keyringOf(api: Api): Keyring {
  return keyrings.get(api.server) ?? new Keyring(api);
}
