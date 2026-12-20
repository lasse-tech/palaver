// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Per-channel minutes templates (#120), encrypted with the channel key; placeholders {datum}/{date}, {uhrzeit}/{time}.

import { type Api, ApiError, type Channel } from "./api";
import { decryptMinutesTemplate, encryptMinutesTemplate, fromBase64, type MinutesTemplateContent, toBase64 } from "./e2ee";
import type { Locale } from "./i18n.svelte";
import { keyringOf } from "./keyring.svelte";
import { clock, day } from "./minutes";

export interface ChannelTemplate extends MinutesTemplateContent {
  id: number;
}

/** Most templates a channel keeps (palaverd's MaxMinutesTemplates). */
export const maxTemplates = 20;

/** The channel's templates; unopenable ones are skipped. */
export async function loadTemplates(api: Api, channel: Channel): Promise<ChannelTemplate[]> {
  const stored = await api.minutesTemplates(channel.id);
  if (stored.length === 0) return [];
  await keyringOf(api).ensure(channel);
  const out: ChannelTemplate[] = [];
  for (const t of stored) {
    let key = keyringOf(api).key(channel.id, t.key_version);
    if (!key) {
      await keyringOf(api).load(channel.id);
      key = keyringOf(api).key(channel.id, t.key_version);
    }
    if (!key) continue;
    try {
      out.push({ id: t.id, ...(await decryptMinutesTemplate(key, channel.id, t.author, t.key_version, fromBase64(t.body))) });
    } catch (err) {
      console.warn("minutes template does not open", t.id, err);
    }
  }
  return out;
}

/** Stores a template: new without id, else replaces it. */
export async function saveTemplate(api: Api, channel: Channel, userId: number, content: MinutesTemplateContent, id?: number): Promise<void> {
  const write = async (): Promise<void> => {
    await keyringOf(api).ensure(channel);
    const cur = keyringOf(api).current(channel.id);
    if (!cur) throw new Error("no channel key");
    const body = toBase64(await encryptMinutesTemplate(cur.key, channel.id, userId, cur.version, content));
    if (id === undefined) await api.addMinutesTemplate(channel.id, cur.version, body);
    else await api.updateMinutesTemplate(channel.id, id, cur.version, body);
  };
  try {
    await write();
  } catch (err) {
    // Key rotated: retry with the newest.
    if (!(err instanceof ApiError && err.code === "key_version_stale")) throw err;
    await keyringOf(api).load(channel.id);
    await write();
  }
}

/** Template text with date and time placeholders filled. */
export function fillTemplate(text: string, now: Date, locale: Locale): string {
  return text.replace(/\{(datum|date)\}/g, day(now, locale)).replace(/\{(uhrzeit|time)\}/g, clock(now, locale));
}
