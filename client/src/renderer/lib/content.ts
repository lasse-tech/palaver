// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Opens messages, reactions and MOTDs; landing channel plain (docs/e2ee.md). Plain content counts only in the
// landing channel, ciphertext only elsewhere: a server cannot slip plain text into an encrypted channel.

import type { MessageAuthor, Reaction } from "./api";
import {
  fromBase64,
  type Opened,
  openMotd as openMotdSealed,
  openSignedMessage,
  openSignedReaction,
  type SignatureState,
} from "./e2ee";
import type { Keyring } from "./keyring.svelte";
import { type LinkPreview, sanitize } from "./preview";

/** Where content was posted; `landing` as this device trusts it (lib/landing.ts). */
export interface Room {
  id: number;
  landing: boolean;
}

/** A message or quoted message: author and content. */
interface Sealed {
  author: MessageAuthor | null;
  key_version?: number;
  text?: string;
  body?: string;
  /** Link preview of a plain message (landing channel). */
  preview?: unknown;
}

/** Origin of a forwarded message, as stated by the forwarder. */
export interface ForwardInfo {
  author: string;
  channel: string;
  /** ISO time of the original message. */
  at: string;
  /** Original channel and message; optional. */
  channel_id?: number;
  message_id?: number;
}

/** Opened message: text, link preview, forward origin. */
export interface OpenedMessage {
  text: string;
  preview: LinkPreview | null;
  forward: ForwardInfo | null;
  /** Signed attachment ids; null: landing channel. */
  files: number[] | null;
}

/** Signed file ids; empty if absent or malformed. */
function filesFrom(json: string | null): number[] {
  if (json === null) return [];
  try {
    const v: unknown = JSON.parse(json);
    return Array.isArray(v) ? v.filter((id): id is number => Number.isSafeInteger(id)) : [];
  } catch {
    return [];
  }
}

function forwardFrom(json: string | null): ForwardInfo | null {
  if (json === null) return null;
  try {
    const v: unknown = JSON.parse(json);
    if (typeof v !== "object" || v === null) return null;
    const { author, channel, at, channel_id: channelId, message_id: messageId } = v as Record<string, unknown>;
    const short = (s: unknown): s is string => typeof s === "string" && s.length <= 200;
    if (!short(author) || !short(channel) || !short(at) || Number.isNaN(Date.parse(at))) return null;
    const id = (n: unknown): n is number => typeof n === "number" && Number.isSafeInteger(n) && n > 0;
    return id(channelId) && id(messageId)
      ? { author, channel, at, channel_id: channelId, message_id: messageId }
      : { author, channel, at };
  } catch {
    return null;
  }
}

function previewFrom(json: string | null): LinkPreview | null {
  if (json === null) return null;
  try {
    return sanitize(JSON.parse(json));
  } catch {
    return null;
  }
}

/** Author's signing key and whether it changed. */
function checkWith(ring: Keyring, userId: number): { key: Uint8Array<ArrayBuffer> | null; changed: boolean } {
  const k = ring.authorKey(userId);
  return { key: k.kind === "known" ? k.key : null, changed: k.kind === "changed" };
}

/** Changed key: "unverified" becomes "invalid". */
function judged<T>(opened: Opened<T>, changed: boolean): Opened<T> {
  return changed && opened.signature === "unverified" ? { ...opened, signature: "invalid" } : opened;
}

/** Opened message and signature state; null if not openable; plain: "unsigned". */
export async function openMessage(ring: Keyring, room: Room, m: Sealed): Promise<Opened<OpenedMessage> | null> {
  if (room.landing) {
    if (m.text === undefined) return null;
    return {
      value: { text: m.text, preview: m.preview ? sanitize(m.preview) : null, forward: null, files: null },
      signature: "unsigned",
    };
  }
  const channel = room.id;
  const key = m.key_version === undefined ? undefined : ring.key(channel, m.key_version);
  if (!key || !m.body || !m.author || m.key_version === undefined) return null;
  const check = checkWith(ring, m.author.id);
  try {
    const opened = judged(
      await openSignedMessage(key, channel, m.author.id, m.key_version, fromBase64(m.body), check.key),
      check.changed,
    );
    return {
      value: {
        text: opened.value.text,
        preview: previewFrom(opened.value.preview),
        forward: forwardFrom(opened.value.forward),
        files: filesFrom(opened.value.files),
      },
      signature: opened.signature,
    };
  } catch {
    return null;
  }
}

/** Message text for quotes and notifications; null if not openable or its signature is invalid (no marker there). */
export async function openText(ring: Keyring, room: Room, m: Sealed): Promise<string | null> {
  const opened = await openMessage(ring, room, m);
  return opened && opened.signature !== "invalid" ? opened.value.text : null;
}

/** Reaction emoji and signature state; null if not openable. */
export async function openReaction(
  ring: Keyring,
  room: Room,
  message: number,
  r: Reaction,
): Promise<{ emoji: string; signature: SignatureState } | null> {
  if (room.landing) return r.emoji === undefined ? null : { emoji: r.emoji, signature: "unsigned" };
  const channel = room.id;
  const key = r.key_version === undefined ? undefined : ring.key(channel, r.key_version);
  if (!key || !r.body || r.key_version === undefined) return null;
  const check = checkWith(ring, r.user_id);
  try {
    const opened = judged(
      await openSignedReaction(key, channel, message, r.user_id, r.key_version, fromBase64(r.body), check.key),
      check.changed,
    );
    return { emoji: opened.value, signature: opened.signature };
  } catch {
    return null;
  }
}

/** MOTD text and signature state; null if not openable. */
export async function openMotd(ring: Keyring, room: Room, m: Sealed): Promise<Opened<string> | null> {
  if (room.landing) return m.text === undefined ? null : { value: m.text, signature: "unsigned" };
  const channel = room.id;
  const key = m.key_version === undefined ? undefined : ring.key(channel, m.key_version);
  if (!key || !m.body || !m.author || m.key_version === undefined) return null;
  const check = checkWith(ring, m.author.id);
  try {
    return judged(
      await openMotdSealed(key, channel, m.author.id, m.key_version, fromBase64(m.body), check.key),
      check.changed,
    );
  } catch {
    return null;
  }
}
