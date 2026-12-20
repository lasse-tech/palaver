// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Posts minutes as a Markdown attachment to the voice channel's chat (#120).

import { type Api, ApiError, type Channel, type MessageContent } from "./api";
import { encryptSignedMessage, toBase64 } from "./e2ee";
import { keyringOf } from "./keyring.svelte";

export async function postMinutesFile(
  api: Api,
  channel: Channel,
  userId: number,
  markdown: string,
  fileName: string,
  caption: string,
): Promise<void> {
  const file = new Blob([markdown], { type: "text/markdown" });
  const uploaded = await api.uploadAttachment(channel.id, file, fileName, null, () => undefined);
  const content = async (): Promise<MessageContent> => {
    await keyringOf(api).ensure(channel);
    const cur = keyringOf(api).current(channel.id);
    if (!cur) throw new Error("no channel key");
    const signer = await keyringOf(api).ownSigner();
    // Attachment ID signed with the text.
    const body = await encryptSignedMessage(cur.key, channel.id, userId, cur.version, caption, signer, null, null, JSON.stringify([uploaded.id]));
    return { key_version: cur.version, body: toBase64(body) };
  };
  try {
    await api.postMessage(channel.id, await content(), undefined, [uploaded.id]);
  } catch (err) {
    // Key rotated: retries with the newest key.
    if (!(err instanceof ApiError && err.code === "key_version_stale")) throw err;
    await keyringOf(api).load(channel.id);
    await api.postMessage(channel.id, await content(), undefined, [uploaded.id]);
  }
}
