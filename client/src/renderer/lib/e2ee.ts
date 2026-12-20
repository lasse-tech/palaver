// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// End-to-end encryption per docs/e2ee.md: WebCrypto (HKDF-SHA-256, AES-256-GCM), X25519 and Ed25519 in curves.ts.

import {
  exportPkcs8,
  generateX25519,
  importPrivate,
  importSeed,
  publicOf,
  sharedSecret,
  signEd25519,
  verifyEd25519,
  type CurveKey,
} from "./curves";

const subtle = globalThis.crypto.subtle;
const encoder = new TextEncoder();
const decoder = new TextDecoder();

const NONCE = 12;
const X25519_PUBLIC = 32;

/** AAD and HKDF labels; never change. */
const label = {
  auth: "palaver/auth/v1",
  wrap: "palaver/wrap/v1",
  identity: "palaver/identity/v1",
  recoveryWrap: "palaver/recovery-wrap/v1",
  recoveryAuth: "palaver/recovery-auth/v1",
  recovery: "palaver/recovery/v1",
  channelKey: (channel: number, version: number) => `palaver/channel-key/v1|channel:${String(channel)}|version:${String(version)}`,
  message: (channel: number, author: number, version: number) =>
    `palaver/message/v1|channel:${String(channel)}|author:${String(author)}|version:${String(version)}`,
  reaction: (channel: number, message: number, author: number, version: number) =>
    `palaver/reaction/v1|channel:${String(channel)}|message:${String(message)}|author:${String(author)}|version:${String(version)}`,
  // Version 2: signed messages and reactions (docs/e2ee.md).
  signingSeed: "palaver/signing-seed/v1",
  messageV2: (channel: number, author: number, version: number) =>
    `palaver/message/v2|channel:${String(channel)}|author:${String(author)}|version:${String(version)}`,
  messageSig: (channel: number, author: number, version: number) =>
    `palaver/message-sig/v2|channel:${String(channel)}|author:${String(author)}|version:${String(version)}|`,
  motd: (channel: number, author: number, version: number) =>
    `palaver/motd/v1|channel:${String(channel)}|author:${String(author)}|version:${String(version)}`,
  motdSig: (channel: number, author: number, version: number) =>
    `palaver/motd-sig/v1|channel:${String(channel)}|author:${String(author)}|version:${String(version)}|`,
  forwardSig: (channel: number, author: number, version: number) =>
    `palaver/forward-sig/v1|channel:${String(channel)}|author:${String(author)}|version:${String(version)}|`,
  previewSig: (channel: number, author: number, version: number) =>
    `palaver/preview-sig/v1|channel:${String(channel)}|author:${String(author)}|version:${String(version)}|`,
  filesSig: (channel: number, author: number, version: number) =>
    `palaver/files-sig/v1|channel:${String(channel)}|author:${String(author)}|version:${String(version)}|`,
  reactionV2: (channel: number, message: number, author: number, version: number) =>
    `palaver/reaction/v2|channel:${String(channel)}|message:${String(message)}|author:${String(author)}|version:${String(version)}`,
  reactionSig: (channel: number, message: number, author: number, version: number) =>
    `palaver/reaction-sig/v2|channel:${String(channel)}|message:${String(message)}|author:${String(author)}|version:${String(version)}|`,
  minutes: (channel: number, minutes: number, author: number, version: number) =>
    `palaver/minutes/v1|channel:${String(channel)}|minutes:${String(minutes)}|author:${String(author)}|version:${String(version)}`,
  minutesTemplate: (channel: number, author: number, version: number) =>
    `palaver/minutes-template/v1|channel:${String(channel)}|author:${String(author)}|version:${String(version)}`,
  minutesAwareness: (channel: number, minutes: number, author: number, version: number) =>
    `palaver/minutes-awareness/v1|channel:${String(channel)}|minutes:${String(minutes)}|author:${String(author)}|version:${String(version)}`,
  // Signing in another device by QR code (docs/e2ee.md).
  deviceLink: (link: string) => `palaver/device-link/v1|link:${link}`,
  // Version 3: a member vouches for their X25519 key; a sealer signs each channel key slot.
  identityBinding: (user: number) => `palaver/identity-binding/v1|user:${String(user)}|`,
  keySlotSig: (channel: number, version: number, recipient: number) =>
    `palaver/channel-key-sig/v1|channel:${String(channel)}|version:${String(version)}|recipient:${String(recipient)}|`,
};

// --- bytes ---------------------------------------------------------------

/** Standard base64, as Go encodes []byte in JSON. */
export function toBase64(bytes: Uint8Array): string {
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s);
}

export function fromBase64(s: string): Uint8Array<ArrayBuffer> {
  const bin = atob(s);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

function randomBytes(n: number): Uint8Array<ArrayBuffer> {
  return globalThis.crypto.getRandomValues(new Uint8Array(n));
}

function concat(...parts: Uint8Array[]): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of parts) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}

// --- symmetric -----------------------------------------------------------

async function hkdfBits(ikm: Uint8Array<ArrayBuffer>, info: string, salt = new Uint8Array(0)): Promise<Uint8Array<ArrayBuffer>> {
  const base = await subtle.importKey("raw", ikm, "HKDF", false, ["deriveBits"]);
  const bits = await subtle.deriveBits({ name: "HKDF", hash: "SHA-256", salt, info: encoder.encode(info) }, base, 256);
  return new Uint8Array(bits);
}

function aesKey(raw: Uint8Array<ArrayBuffer>, extractable = false): Promise<CryptoKey> {
  return subtle.importKey("raw", raw, "AES-GCM", extractable, ["encrypt", "decrypt"]);
}

/** nonce ‖ AES-GCM(plaintext), authenticated with aad. */
async function seal(key: CryptoKey, plaintext: Uint8Array<ArrayBuffer>, aad: string): Promise<Uint8Array<ArrayBuffer>> {
  const nonce = randomBytes(NONCE);
  const ct = await subtle.encrypt({ name: "AES-GCM", iv: nonce, additionalData: encoder.encode(aad) }, key, plaintext);
  return concat(nonce, new Uint8Array(ct));
}

/** Inverse of seal; throws if the key or aad does not match. */
async function open(key: CryptoKey, sealed: Uint8Array<ArrayBuffer>, aad: string): Promise<Uint8Array<ArrayBuffer>> {
  const pt = await subtle.decrypt(
    { name: "AES-GCM", iv: sealed.subarray(0, NONCE), additionalData: encoder.encode(aad) },
    key,
    sealed.subarray(NONCE),
  );
  return new Uint8Array(pt);
}

// --- password ------------------------------------------------------------

export interface PasswordKeys {
  /** Sent to the server instead of the password (base64url, 43 characters). */
  authKey: string;
  /** Wraps the identity key; never leaves the device. */
  wrapKey: CryptoKey;
}

export function newSalt(): Uint8Array<ArrayBuffer> {
  return randomBytes(16);
}

/** Derives login secret and wrap key from the password (scrypt + HKDF). */
export async function passwordKeys(password: string, salt: Uint8Array): Promise<PasswordKeys> {
  const master = new Uint8Array(await window.palaver.scrypt(password, salt));
  const auth = await hkdfBits(master, label.auth);
  const wrap = await hkdfBits(master, label.wrap);
  const authKey = toBase64(auth).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
  return { authKey, wrapKey: await aesKey(wrap) };
}

// --- identity ------------------------------------------------------------

/** An unlocked identity: the private key for opening channel keys. */
export interface Identity {
  privateKey: CurveKey;
  publicKey: Uint8Array<ArrayBuffer>;
  /** PKCS#8, to keep on this device and to wrap. */
  pkcs8: Uint8Array<ArrayBuffer>;
}

export async function newIdentity(): Promise<Identity> {
  const pair = await generateX25519(true);
  return { ...pair, pkcs8: await exportPkcs8(pair.privateKey) };
}

/** Rebuilds an identity from its PKCS#8 form. */
export async function identityFromPkcs8(pkcs8: Uint8Array<ArrayBuffer>): Promise<Identity> {
  const privateKey = await importPrivate("X25519", pkcs8, true);
  return { privateKey, publicKey: await publicOf(privateKey), pkcs8 };
}

export function wrapIdentity(identity: Identity, wrapKey: CryptoKey): Promise<Uint8Array<ArrayBuffer>> {
  return seal(wrapKey, identity.pkcs8, label.identity);
}

export async function unwrapIdentity(wrapped: Uint8Array<ArrayBuffer>, wrapKey: CryptoKey): Promise<Identity> {
  return identityFromPkcs8(await open(wrapKey, wrapped, label.identity));
}

// --- backup keys -----------------------------------------------------------

const BASE32 = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"; // Crockford

/** A backup key: 20 random bytes, shown as 8 groups of 4 Crockford base32 characters. */
export interface BackupKey {
  code: string;
  bytes: Uint8Array<ArrayBuffer>;
}

export function newBackupKey(): BackupKey {
  const bytes = randomBytes(20);
  let bits = 0;
  let value = 0;
  let out = "";
  for (const b of bytes) {
    value = (value << 8) | b;
    bits += 8;
    while (bits >= 5) {
      out += BASE32.charAt((value >>> (bits - 5)) & 31);
      bits -= 5;
    }
  }
  return { code: out.match(/.{4}/g)?.join("-") ?? out, bytes };
}

/** Parses what the user typed; tolerant of case, dashes, spaces and O/I/L. */
export function parseBackupKey(input: string): BackupKey | null {
  const clean = input
    .toUpperCase()
    .replace(/[\s-]/g, "")
    .replaceAll("O", "0")
    .replace(/[IL]/g, "1");
  if (clean.length !== 32) return null;
  const bytes = new Uint8Array(20);
  let bits = 0;
  let value = 0;
  let at = 0;
  for (const ch of clean) {
    const v = BASE32.indexOf(ch);
    if (v < 0) return null;
    value = ((value << 5) | v) & 0xffff;
    bits += 5;
    if (bits >= 8) {
      bytes[at++] = (value >>> (bits - 8)) & 0xff;
      bits -= 8;
    }
  }
  return { code: clean.match(/.{4}/g)?.join("-") ?? clean, bytes };
}

/** What the server keeps for one backup key. */
export interface RecoveryEntry {
  verifier: Uint8Array<ArrayBuffer>;
  wrapped: Uint8Array<ArrayBuffer>;
}

async function backupKeyParts(key: BackupKey): Promise<{ wrapKey: CryptoKey; verifier: Uint8Array<ArrayBuffer> }> {
  return {
    wrapKey: await aesKey(await hkdfBits(key.bytes, label.recoveryWrap)),
    verifier: await hkdfBits(key.bytes, label.recoveryAuth),
  };
}

export async function recoveryEntry(identity: Identity, key: BackupKey): Promise<RecoveryEntry> {
  const { wrapKey, verifier } = await backupKeyParts(key);
  return { verifier, wrapped: await seal(wrapKey, identity.pkcs8, label.recovery) };
}

/** Tries a backup key on a wrapped identity; null if it does not fit. */
export async function openWithBackupKey(
  key: BackupKey,
  wrapped: Uint8Array<ArrayBuffer>,
): Promise<{ identity: Identity; verifier: Uint8Array<ArrayBuffer> } | null> {
  const { wrapKey, verifier } = await backupKeyParts(key);
  try {
    return { identity: await identityFromPkcs8(await open(wrapKey, wrapped, label.recovery)), verifier };
  } catch {
    return null;
  }
}

// --- channel keys ------------------------------------------------------------

/** A fresh, extractable channel key. */
export async function newChannelKey(): Promise<CryptoKey> {
  return aesKey(randomBytes(32), true);
}

async function sharedKey(
  priv: CurveKey,
  peerPublic: Uint8Array<ArrayBuffer>,
  salt: Uint8Array<ArrayBuffer>,
  info: string,
): Promise<CryptoKey> {
  return aesKey(await hkdfBits(await sharedSecret(priv, peerPublic), info, salt));
}

/** Seals a channel key to a member: ephemeral public key ‖ nonce ‖ ciphertext. */
export async function sealChannelKey(
  raw: Uint8Array<ArrayBuffer>,
  recipient: Uint8Array<ArrayBuffer>,
  channel: number,
  version: number,
): Promise<Uint8Array<ArrayBuffer>> {
  const { privateKey, publicKey: ephPublic } = await generateX25519(false);
  const info = label.channelKey(channel, version);
  const key = await sharedKey(privateKey, recipient, concat(ephPublic, recipient), info);
  return concat(ephPublic, await seal(key, raw, info));
}

/** Opens a channel key sealed to this identity. */
export async function openChannelKey(
  sealed: Uint8Array<ArrayBuffer>,
  identity: Identity,
  channel: number,
  version: number,
): Promise<CryptoKey> {
  const ephPublic = sealed.slice(0, X25519_PUBLIC);
  const info = label.channelKey(channel, version);
  const key = await sharedKey(identity.privateKey, ephPublic, concat(ephPublic, identity.publicKey), info);
  return aesKey(await open(key, sealed.slice(X25519_PUBLIC), info), true);
}

// --- signing in another device -------------------------------------------------

/** The new device's one-time key pair for a QR sign-in; the private key never leaves memory. */
export interface LinkKey {
  privateKey: CurveKey;
  publicKey: Uint8Array<ArrayBuffer>;
}

/** A one-time link key; exportable only when it travels in a QR code (signing in the phone, lib/device-link.ts). */
export function newLinkKey(exportable = false): Promise<LinkKey> {
  return generateX25519(exportable);
}

/** The private half of an exportable link key (PKCS#8). */
export function exportLinkKey(key: LinkKey): Promise<Uint8Array<ArrayBuffer>> {
  return exportPkcs8(key.privateKey);
}

/** A link key from a QR code: its private half (PKCS#8) and public key. */
export async function importLinkKey(
  pkcs8: Uint8Array<ArrayBuffer>,
  publicKey: Uint8Array<ArrayBuffer>,
): Promise<LinkKey> {
  const privateKey = await importPrivate("X25519", pkcs8, false);
  return { privateKey, publicKey };
}

/** Seals the identity to the new device's link key, like a channel key to a member. */
export async function sealIdentityForLink(
  identity: Identity,
  recipient: Uint8Array<ArrayBuffer>,
  link: string,
): Promise<Uint8Array<ArrayBuffer>> {
  const { privateKey, publicKey: ephPublic } = await generateX25519(false);
  const info = label.deviceLink(link);
  const key = await sharedKey(privateKey, recipient, concat(ephPublic, recipient), info);
  return concat(ephPublic, await seal(key, identity.pkcs8, info));
}

/** Opens the identity sealed to this device's link key. */
export async function openIdentityFromLink(
  sealed: Uint8Array<ArrayBuffer>,
  linkKey: LinkKey,
  link: string,
): Promise<Identity> {
  const ephPublic = sealed.slice(0, X25519_PUBLIC);
  const info = label.deviceLink(link);
  const key = await sharedKey(linkKey.privateKey, ephPublic, concat(ephPublic, linkKey.publicKey), info);
  return identityFromPkcs8(await open(key, sealed.slice(X25519_PUBLIC), info));
}

/** The raw bytes of a channel key, to seal it for someone else. */
export async function exportChannelKey(key: CryptoKey): Promise<Uint8Array<ArrayBuffer>> {
  return new Uint8Array(await subtle.exportKey("raw", key));
}

// --- messages ---------------------------------------------------------------

/** The message text; throws if key, channel, author or version do not match. */
async function decryptMessage(
  key: CryptoKey,
  channel: number,
  author: number,
  version: number,
  body: Uint8Array<ArrayBuffer>,
): Promise<string> {
  const json: unknown = JSON.parse(decoder.decode(await open(key, body, label.message(channel, author, version))));
  if (typeof json === "object" && json !== null && "text" in json && typeof json.text === "string") return json.text;
  throw new Error("message without text");
}

// --- signatures (version 2) ---------------------------------------------------

/** An account's Ed25519 key pair, derived from its identity key. */
export interface Signer {
  privateKey: CurveKey;
  /** Raw, 32 bytes; published on the server. */
  publicKey: Uint8Array<ArrayBuffer>;
}

/** The identity's signing key; derived, never stored. */
export async function signerFor(identity: Identity): Promise<Signer> {
  const seed = await hkdfBits(identity.pkcs8, label.signingSeed);
  const privateKey = await importSeed(seed);
  return { privateKey, publicKey: await publicOf(privateKey) };
}

async function sign(signer: Signer, prefix: string, content: string): Promise<string> {
  const data = concat(encoder.encode(prefix), encoder.encode(content));
  return toBase64(await signEd25519(signer.privateKey, data));
}

async function verify(publicKey: Uint8Array<ArrayBuffer>, prefix: string, content: string, sig: string): Promise<boolean> {
  try {
    const data = concat(encoder.encode(prefix), encoder.encode(content));
    return await verifyEd25519(publicKey, fromBase64(sig), data);
  } catch {
    return false;
  }
}

function signBytes(signer: Signer, prefix: string, content: Uint8Array): Promise<Uint8Array<ArrayBuffer>> {
  return signEd25519(signer.privateKey, concat(encoder.encode(prefix), content));
}

async function verifyBytes(
  publicKey: Uint8Array<ArrayBuffer>,
  prefix: string,
  content: Uint8Array,
  sig: Uint8Array<ArrayBuffer>,
): Promise<boolean> {
  try {
    return await verifyEd25519(publicKey, sig, concat(encoder.encode(prefix), content));
  } catch {
    return false;
  }
}

// --- version 3: authenticated channel keys -----------------------------------

/** A member's signature over their own X25519 public key (published once). */
export function signIdentityBinding(
  signer: Signer,
  user: number,
  publicKey: Uint8Array<ArrayBuffer>,
): Promise<Uint8Array<ArrayBuffer>> {
  return signBytes(signer, label.identityBinding(user), publicKey);
}

/** Whether a member's X25519 public key carries their signature. */
export function verifyIdentityBinding(
  signingKey: Uint8Array<ArrayBuffer>,
  user: number,
  publicKey: Uint8Array<ArrayBuffer>,
  sig: Uint8Array<ArrayBuffer>,
): Promise<boolean> {
  return verifyBytes(signingKey, label.identityBinding(user), publicKey, sig);
}

/** The sealer's signature over a channel key slot: recipient key ‖ sealed key. */
export function signKeySlot(
  signer: Signer,
  channel: number,
  version: number,
  recipient: number,
  recipientKey: Uint8Array<ArrayBuffer>,
  sealed: Uint8Array<ArrayBuffer>,
): Promise<Uint8Array<ArrayBuffer>> {
  return signBytes(signer, label.keySlotSig(channel, version, recipient), concat(recipientKey, sealed));
}

/** Whether a channel key slot was signed by the given sealer. */
export function verifyKeySlot(
  signingKey: Uint8Array<ArrayBuffer>,
  channel: number,
  version: number,
  recipient: number,
  recipientKey: Uint8Array<ArrayBuffer>,
  sealed: Uint8Array<ArrayBuffer>,
  sig: Uint8Array<ArrayBuffer>,
): Promise<boolean> {
  return verifyBytes(signingKey, label.keySlotSig(channel, version, recipient), concat(recipientKey, sealed), sig);
}

/** Signature check result; "unverified": author key unknown, "unsigned": version 1. */
export type SignatureState = "valid" | "invalid" | "unverified" | "unsigned";

/** Opened content and what its signature says. */
export interface Opened<T> {
  value: T;
  signature: SignatureState;
}

/** A string field of a decrypted JSON object, or undefined. */
function field(json: unknown, name: string): string | undefined {
  if (typeof json !== "object" || json === null || !(name in json)) return undefined;
  const v: unknown = (json as Record<string, unknown>)[name];
  return typeof v === "string" ? v : undefined;
}

/** Encrypts and signs a message (version 2); preview, forward and files signed separately. */
export async function encryptSignedMessage(
  key: CryptoKey,
  channel: number,
  author: number,
  version: number,
  text: string,
  signer: Signer,
  preview: string | null = null,
  forward: string | null = null,
  files: string | null = null,
): Promise<Uint8Array<ArrayBuffer>> {
  const sig = await sign(signer, label.messageSig(channel, author, version), text);
  const payload: Record<string, string> = { text, sig };
  if (preview !== null) {
    payload.preview = preview;
    payload.psig = await sign(signer, label.previewSig(channel, author, version), JSON.stringify([text, preview]));
  }
  if (forward !== null) {
    payload.forward = forward;
    payload.fsig = await sign(signer, label.forwardSig(channel, author, version), JSON.stringify([text, forward]));
  }
  if (files !== null) {
    // Attachment ids, signed by the author.
    payload.files = files;
    payload.xsig = await sign(signer, label.filesSig(channel, author, version), JSON.stringify([text, files]));
  }
  return seal(key, encoder.encode(JSON.stringify(payload)), label.messageV2(channel, author, version));
}

/** An opened message: text, link preview, forward origin and file ids (JSON). */
export interface MessageContentOpened {
  text: string;
  preview: string | null;
  forward: string | null;
  files: string | null;
}

/** Opens a message of either version; checks a version 2 signature (authorKey null: unknown). */
export async function openSignedMessage(
  key: CryptoKey,
  channel: number,
  author: number,
  version: number,
  body: Uint8Array<ArrayBuffer>,
  authorKey: Uint8Array<ArrayBuffer> | null,
): Promise<Opened<MessageContentOpened>> {
  let plain: Uint8Array<ArrayBuffer>;
  try {
    plain = await open(key, body, label.messageV2(channel, author, version));
  } catch {
    const text = await decryptMessage(key, channel, author, version, body);
    return { value: { text, preview: null, forward: null, files: null }, signature: "unsigned" };
  }
  const json: unknown = JSON.parse(decoder.decode(plain));
  const text = field(json, "text");
  const sig = field(json, "sig");
  if (text === undefined || sig === undefined) throw new Error("message without text or signature");
  // Optional fields, each with its own signature over text and field.
  const extras = [
    { value: field(json, "preview") ?? null, sig: field(json, "psig"), prefix: label.previewSig(channel, author, version) },
    { value: field(json, "forward") ?? null, sig: field(json, "fsig"), prefix: label.forwardSig(channel, author, version) },
    { value: field(json, "files") ?? null, sig: field(json, "xsig"), prefix: label.filesSig(channel, author, version) },
  ];
  const bare = { text, preview: null, forward: null, files: null };
  if (extras.some((x) => x.value !== null && x.sig === undefined)) return { value: bare, signature: "invalid" };
  const value = {
    text,
    preview: extras[0]?.value ?? null,
    forward: extras[1]?.value ?? null,
    files: extras[2]?.value ?? null,
  };
  if (!authorKey) return { value, signature: "unverified" };
  if (!(await verify(authorKey, label.messageSig(channel, author, version), text, sig))) {
    return { value: bare, signature: "invalid" };
  }
  for (const x of extras) {
    // Bad field signature: drop all fields.
    if (x.value !== null && x.sig !== undefined && !(await verify(authorKey, x.prefix, JSON.stringify([text, x.value]), x.sig))) {
      return { value: bare, signature: "invalid" };
    }
  }
  return { value, signature: "valid" };
}

/** Encrypts and signs a reaction (version 2). */
export async function encryptSignedReaction(
  key: CryptoKey,
  channel: number,
  message: number,
  author: number,
  version: number,
  emoji: string,
  signer: Signer,
): Promise<Uint8Array<ArrayBuffer>> {
  const sig = await sign(signer, label.reactionSig(channel, message, author, version), emoji);
  return seal(
    key,
    encoder.encode(JSON.stringify({ emoji, sig })),
    label.reactionV2(channel, message, author, version),
  );
}

/** Opens a reaction of either version, as openSignedMessage. */
export async function openSignedReaction(
  key: CryptoKey,
  channel: number,
  message: number,
  author: number,
  version: number,
  body: Uint8Array<ArrayBuffer>,
  authorKey: Uint8Array<ArrayBuffer> | null,
): Promise<Opened<string>> {
  let plain: Uint8Array<ArrayBuffer>;
  try {
    plain = await open(key, body, label.reactionV2(channel, message, author, version));
  } catch {
    return {
      value: await decryptReaction(key, channel, message, author, version, body),
      signature: "unsigned",
    };
  }
  const json: unknown = JSON.parse(decoder.decode(plain));
  const emoji = field(json, "emoji");
  const sig = field(json, "sig");
  if (emoji === undefined || sig === undefined) throw new Error("reaction without emoji or signature");
  if (!authorKey) return { value: emoji, signature: "unverified" };
  const ok = await verify(authorKey, label.reactionSig(channel, message, author, version), emoji, sig);
  return { value: emoji, signature: ok ? "valid" : "invalid" };
}

// --- reactions --------------------------------------------------------------

/** The emoji; throws if anything does not match. */
async function decryptReaction(
  key: CryptoKey,
  channel: number,
  message: number,
  author: number,
  version: number,
  body: Uint8Array<ArrayBuffer>,
): Promise<string> {
  const json: unknown = JSON.parse(
    decoder.decode(await open(key, body, label.reaction(channel, message, author, version))),
  );
  if (typeof json === "object" && json !== null && "emoji" in json && typeof json.emoji === "string") return json.emoji;
  throw new Error("reaction without emoji");
}

// --- message of the day -------------------------------------------------------

/** Encrypts and signs a channel's message of the day (own labels). */
export async function encryptMotd(
  key: CryptoKey,
  channel: number,
  author: number,
  version: number,
  text: string,
  signer: Signer,
): Promise<Uint8Array<ArrayBuffer>> {
  const sig = await sign(signer, label.motdSig(channel, author, version), text);
  return seal(key, encoder.encode(JSON.stringify({ text, sig })), label.motd(channel, author, version));
}

/** Opens a message of the day and checks its signature (authorKey null: not known). */
export async function openMotd(
  key: CryptoKey,
  channel: number,
  author: number,
  version: number,
  body: Uint8Array<ArrayBuffer>,
  authorKey: Uint8Array<ArrayBuffer> | null,
): Promise<Opened<string>> {
  const json: unknown = JSON.parse(decoder.decode(await open(key, body, label.motd(channel, author, version))));
  const text = field(json, "text");
  const sig = field(json, "sig");
  if (text === undefined || sig === undefined) throw new Error("motd without text or signature");
  if (!authorKey) return { value: text, signature: "unverified" };
  const ok = await verify(authorKey, label.motdSig(channel, author, version), text, sig);
  return { value: text, signature: ok ? "valid" : "invalid" };
}

// --- minutes (#120) -------------------------------------------------------------

/** Where a minutes update or cursor belongs; the ciphertext is bound to all of it. */
export interface MinutesScope {
  channel: number;
  minutes: number;
  author: number;
  version: number;
}

/** Encrypts a minutes Yjs update, or with awareness a cursor report; unsigned, author in the label. */
export function encryptMinutes(key: CryptoKey, at: MinutesScope, data: Uint8Array, awareness = false): Promise<Uint8Array<ArrayBuffer>> {
  const aad = (awareness ? label.minutesAwareness : label.minutes)(at.channel, at.minutes, at.author, at.version);
  return seal(key, data.slice(), aad);
}

/** Inverse of encryptMinutes; throws if anything of the scope does not match. */
export function decryptMinutes(
  key: CryptoKey,
  at: MinutesScope,
  body: Uint8Array<ArrayBuffer>,
  awareness = false,
): Promise<Uint8Array<ArrayBuffer>> {
  const aad = (awareness ? label.minutesAwareness : label.minutes)(at.channel, at.minutes, at.author, at.version);
  return open(key, body, aad);
}

/** A minutes template: its name and Markdown, as the channel's members see them. */
export interface MinutesTemplateContent {
  name: string;
  text: string;
}

/** Encrypts a minutes template for its channel; bound to channel, author and key version. */
export function encryptMinutesTemplate(
  key: CryptoKey,
  channel: number,
  author: number,
  version: number,
  content: MinutesTemplateContent,
): Promise<Uint8Array<ArrayBuffer>> {
  return seal(key, encoder.encode(JSON.stringify(content)), label.minutesTemplate(channel, author, version));
}

/** Inverse of encryptMinutesTemplate; throws if it does not open or is not a template. */
export async function decryptMinutesTemplate(
  key: CryptoKey,
  channel: number,
  author: number,
  version: number,
  body: Uint8Array<ArrayBuffer>,
): Promise<MinutesTemplateContent> {
  const json: unknown = JSON.parse(decoder.decode(await open(key, body, label.minutesTemplate(channel, author, version))));
  const name = field(json, "name");
  const text = field(json, "text");
  if (name === undefined || text === undefined) throw new Error("not a minutes template");
  return { name, text };
}
