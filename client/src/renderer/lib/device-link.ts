// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Signing in another device by QR code (docs/e2ee.md, "Signing in another device"). The new device opens a link and
// shows server, link id and its one-time public key as a QR code; the Android app scans it and, once confirmed,
// hands over a fresh session and the identity sealed to that key. The server never sees the identity.

import type { SignedIn } from "./account";
import { Api, ApiError, normalizeServer } from "./api";
import {
  exportLinkKey,
  fromBase64,
  type Identity,
  importLinkKey,
  newLinkKey,
  openIdentityFromLink,
  sealIdentityForLink,
  toBase64,
} from "./e2ee";
import { ClientError } from "./messages";

const scheme = "palaver-link:1";

/** What the QR code says. */
export interface LinkCode {
  server: string;
  id: string;
  key: Uint8Array<ArrayBuffer>;
}

function toBase64Url(bytes: Uint8Array): string {
  return toBase64(bytes).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
}

function fromBase64Url(s: string): Uint8Array<ArrayBuffer> {
  const b = s.replaceAll("-", "+").replaceAll("_", "/");
  return fromBase64(b + "=".repeat((4 - (b.length % 4)) % 4));
}

export function formatLinkCode(code: LinkCode): string {
  const q = new URLSearchParams({ s: code.server, i: code.id, k: toBase64Url(code.key) });
  return `${scheme}?${q.toString()}`;
}

/** The scanned text as a link code; null if it is none. */
export function parseLinkCode(text: string): LinkCode | null {
  if (!text.startsWith(`${scheme}?`)) return null;
  const q = new URLSearchParams(text.slice(scheme.length + 1));
  const server = q.get("s");
  const id = q.get("i");
  const k = q.get("k");
  if (!server || !id || !k) return null;
  try {
    const key = fromBase64Url(k);
    return key.length === 32 ? { server: normalizeServer(server), id, key } : null;
  } catch {
    return null;
  }
}

/** A link waiting on this device: its QR code text and the wait for the approval. */
export interface PendingLink {
  code: string;
  /** Resolves once approved; rejects when the link expired or `signal` aborted. */
  signedIn: Promise<SignedIn>;
}

/** Opens a link on `server` for this device. */
export async function startLink(server: string, signal: AbortSignal): Promise<PendingLink> {
  const anon = new Api(server);
  const linkKey = await newLinkKey();
  const { id, secret } = await anon.createDeviceLink();
  const code = formatLinkCode({ server, id, key: linkKey.publicKey });
  const signedIn = (async (): Promise<SignedIn> => {
    for (;;) {
      if (signal.aborted) throw new ApiError("aborted", 0);
      const claim = await anon.claimDeviceLink(id, secret);
      if (!claim) continue;
      const identity = await openIdentityFromLink(fromBase64(claim.sealed), linkKey, id);
      return { api: anon.withToken(claim.token), token: claim.token, identity };
    }
  })();
  return { code, signedIn };
}

/** Signs the device behind `code` in to this account; the server must be this one. */
export async function approveLink(api: Api, identity: Identity, code: LinkCode): Promise<void> {
  if (code.server !== api.server) throw new ClientError("error.deviceLinkServer");
  const sealed = await sealIdentityForLink(identity, code.key, code.id);
  await api.approveDeviceLink(code.id, toBase64(sealed));
}

// The other way round (#135): a signed-in device shows the code, the phone scans it and is signed in at once. The code
// carries the claim secret and the one-time private key: whoever reads it while it is valid gets the account.

const joinScheme = "palaver-join:1";

/** What a sign-in code for the phone says. */
export interface JoinCode {
  server: string;
  id: string;
  secret: string;
  /** The one-time link key: private half (PKCS#8) and public key. */
  privateKey: Uint8Array<ArrayBuffer>;
  publicKey: Uint8Array<ArrayBuffer>;
}

export function formatJoinCode(code: JoinCode): string {
  const q = new URLSearchParams({
    s: code.server,
    i: code.id,
    c: code.secret,
    k: toBase64Url(code.privateKey),
    p: toBase64Url(code.publicKey),
  });
  return `${joinScheme}?${q.toString()}`;
}

/** The scanned text as a sign-in code; null if it is none. */
export function parseJoinCode(text: string): JoinCode | null {
  if (!text.startsWith(`${joinScheme}?`)) return null;
  const q = new URLSearchParams(text.slice(joinScheme.length + 1));
  const server = q.get("s");
  const id = q.get("i");
  const secret = q.get("c");
  const k = q.get("k");
  const p = q.get("p");
  if (!server || !id || !secret || !k || !p) return null;
  try {
    const publicKey = fromBase64Url(p);
    return publicKey.length === 32
      ? { server: normalizeServer(server), id, secret, privateKey: fromBase64Url(k), publicKey }
      : null;
  } catch {
    return null;
  }
}

/** Signs this account in ahead for the device that scans the returned code (valid while the link lives, once; `cancelJoin` drops it). */
export async function offerJoin(api: Api, identity: Identity): Promise<{ id: string; code: string }> {
  const { id, secret } = await new Api(api.server).createDeviceLink();
  const linkKey = await newLinkKey(true);
  const sealed = await sealIdentityForLink(identity, linkKey.publicKey, id);
  await api.approveDeviceLink(id, toBase64(sealed));
  const code = formatJoinCode({
    server: api.server,
    id,
    secret,
    privateKey: await exportLinkKey(linkKey),
    publicKey: linkKey.publicKey,
  });
  return { id, code };
}

/** Drops an offered, unscanned code on the server. */
export function cancelJoin(api: Api, id: string): void {
  api.cancelDeviceLink(id).catch(() => undefined);
}

/** Signs this device in with a scanned code. */
export async function claimJoin(code: JoinCode): Promise<SignedIn> {
  const anon = new Api(code.server);
  const linkKey = await importLinkKey(code.privateKey, code.publicKey);
  // Approved before the code was shown: the first claim answers.
  for (;;) {
    const claim = await anon.claimDeviceLink(code.id, code.secret);
    if (!claim) continue;
    const identity = await openIdentityFromLink(fromBase64(claim.sealed), linkKey, code.id);
    return { api: anon.withToken(claim.token), token: claim.token, identity };
  }
}
