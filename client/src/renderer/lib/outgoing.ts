// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// What a text channel sends: messages, reactions, the message of the day, forwards.

import { type Api, ApiError, type Channel, type MessageContent, type ReactionContent } from "./api";
import type { ForwardInfo } from "./content";
import { encryptMotd, encryptSignedMessage, encryptSignedReaction, toBase64 } from "./e2ee";
import { t } from "./i18n.svelte";
import { type Keyring, keyringOf } from "./keyring.svelte";
import * as previews from "./preview";
import type { Shown } from "./timeline";

/** Server limit for a message's ciphertext (server/internal/api/messages.go). */
const maxCiphertext = 32 * 1024;

/** Runs a write with the channel's newest key; on key_version_stale loads it and retries once. */
export async function withNewestKey<T>(api: Api, channelId: number, write: () => Promise<T>): Promise<T> {
  try {
    return await write();
  } catch (err) {
    if (!(err instanceof ApiError && err.code === "key_version_stale")) throw err;
    await keyringOf(api).load(channelId);
    return write();
  }
}

/** Signed ciphertext of a message; a too large preview loses its image, then goes. */
async function seal(
  ring: Keyring,
  target: Channel,
  meId: number,
  text: string,
  preview: previews.LinkPreview | null,
  forward: ForwardInfo | null,
  fileIds: number[] | null = null,
): Promise<MessageContent> {
  const cur = ring.current(target.id);
  if (!cur) throw new Error("no channel key");
  const signer = await ring.ownSigner();
  const forwardJson = forward ? JSON.stringify(forward) : null;
  const filesJson = fileIds?.length ? JSON.stringify(fileIds) : null;
  const tries = preview ? [preview, previews.withoutImage(preview), null] : [null];
  let body = new Uint8Array();
  for (const p of tries) {
    const json = p ? JSON.stringify(p) : null;
    body = await encryptSignedMessage(
      cur.key,
      target.id,
      meId,
      cur.version,
      text,
      signer,
      json,
      forwardJson,
      filesJson,
    );
    if (body.length <= maxCiphertext) break;
  }
  return { key_version: cur.version, body: toBase64(body) };
}

/** A message's content: signed ciphertext, or plain in the landing channel. */
export async function messageContent(
  ring: Keyring,
  channel: Channel,
  meId: number,
  text: string,
  preview: previews.LinkPreview | null = null,
  fileIds: number[] | null = null,
): Promise<MessageContent> {
  if (channel.landing) return preview ? { text, preview } : { text };
  return seal(ring, channel, meId, text, preview, null, fileIds);
}

export async function reactionContent(
  ring: Keyring,
  channel: Channel,
  meId: number,
  messageId: number,
  emoji: string,
): Promise<ReactionContent> {
  if (channel.landing) return { emoji };
  const cur = ring.current(channel.id);
  if (!cur) throw new Error("no channel key");
  const signer = await ring.ownSigner();
  const sealed = await encryptSignedReaction(cur.key, channel.id, messageId, meId, cur.version, emoji, signer);
  return { key_version: cur.version, body: toBase64(sealed) };
}

export async function motdContent(ring: Keyring, channel: Channel, meId: number, text: string): Promise<MessageContent> {
  if (channel.landing) return { text };
  const cur = ring.current(channel.id);
  if (!cur) throw new Error("no channel key");
  const signer = await ring.ownSigner();
  const sealed = await encryptMotd(cur.key, channel.id, meId, cur.version, text, signer);
  return { key_version: cur.version, body: toBase64(sealed) };
}

/**
 * Forwards a message into another encrypted channel: sealed with its key,
 * signed by the forwarder, with origin; files copied by the server.
 */
export async function forwardMessage(api: Api, from: Channel, meId: number, m: Shown, target: Channel): Promise<void> {
  if (m.text === null) return;
  const text = m.text;
  const ring = keyringOf(api);
  await ring.ensure(target);
  // forward of a forward: first original
  const forward: ForwardInfo = m.forward ?? {
    author: m.author?.display_name ?? t("text.deleted"),
    channel: from.name,
    at: m.at.toISOString(),
    channel_id: from.id,
    message_id: m.id,
  };
  const copies = await Promise.all(m.files.map((f) => api.copyAttachment(target.id, from.id, f.id)));
  const fileIds = copies.map((f) => f.id);
  await withNewestKey(api, target.id, async () =>
    api.postMessage(target.id, await seal(ring, target, meId, text, m.preview, forward, fileIds), undefined, fileIds),
  );
}
