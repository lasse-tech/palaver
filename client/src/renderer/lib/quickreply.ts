// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Notification reply (Android, #55): encrypted, signed text without preview or files.

import { type Api, ApiError, type Channel, type MessageContent } from "./api";
import { encryptSignedMessage, toBase64 } from "./e2ee";
import { keyringOf } from "./keyring.svelte";
import { encodeMentions, type Mentionable } from "./markup";

export async function postQuickReply(
  api: Api,
  channel: Channel,
  userId: number,
  members: Mentionable[],
  typed: string,
): Promise<void> {
  const text = encodeMentions(typed.trim(), members);
  if (!text) return;
  const content = async (): Promise<MessageContent> => {
    if (channel.landing) return { text };
    await keyringOf(api).ensure(channel);
    const cur = keyringOf(api).current(channel.id);
    if (!cur) throw new Error("no channel key");
    const signer = await keyringOf(api).ownSigner();
    const body = await encryptSignedMessage(cur.key, channel.id, userId, cur.version, text, signer);
    return { key_version: cur.version, body: toBase64(body) };
  };
  try {
    await api.postMessage(channel.id, await content());
  } catch (err) {
    // Key rotated: retry with the newest.
    if (!(err instanceof ApiError && err.code === "key_version_stale")) throw err;
    await keyringOf(api).load(channel.id);
    await api.postMessage(channel.id, await content());
  }
}
