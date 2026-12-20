// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// A text channel's message of the day: loaded, shown, confirmed, edited.

import type { Api, Channel, MessageAuthor } from "./api";
import { openMotd } from "./content";
import type { SignatureState } from "./e2ee";
import { keyringOf } from "./keyring.svelte";
import { motdContent, withNewestKey } from "./outgoing";

export interface MotdView {
  rev: number;
  text: string | null;
  signature: SignatureState;
  author: MessageAuthor | null;
  /** ISO time. */
  updatedAt: string;
  requireAck: boolean;
}

export class Motd {
  /** Newest revision marked seen from here (non-reactive). */
  #seen = 0;
  /** Channel the message belongs to. */
  #channel = 0;

  value = $state<MotdView | null>(null);
  /** Card shown in the timeline. */
  shown = $state(false);
  editing = $state(false);
  /** Shown one waits for the member's confirmation. */
  readonly pending = $derived(this.value !== null && this.value.requireAck && this.value.rev > this.#seen);

  /** Switches to a channel; a different one starts without a message shown. */
  follow(id: number): void {
    if (id === this.#channel) return;
    this.#channel = id;
    this.value = null;
    this.shown = false;
    this.editing = false;
    this.#seen = 0;
  }

  /** Loads it; shows it if this revision is unseen and marks it seen unless it asks for confirmation. */
  async load(api: Api, id: number, encrypted: boolean, rev: number, seenRev: number): Promise<void> {
    if (rev === 0) {
      this.value = null;
      this.shown = false;
      return;
    }
    if (encrypted && !keyringOf(api).current(id)) await keyringOf(api).load(id);
    const m = await api.motd(id);
    if (id !== this.#channel) return;
    if (!m) {
      this.value = null;
      this.shown = false;
      return;
    }
    const opened = await openMotd(keyringOf(api), { id, landing: !encrypted }, m);
    this.value = {
      rev: m.rev,
      text: opened?.value ?? null,
      signature: opened?.signature ?? "unsigned",
      author: m.author,
      updatedAt: m.updated_at,
      requireAck: m.require_ack === true,
    };
    if (m.rev > Math.max(seenRev, this.#seen)) {
      this.shown = true;
      if (!m.require_ack) this.markSeen(api, id, m.rev);
    }
  }

  markSeen(api: Api, id: number, rev: number): void {
    this.#seen = rev;
    api.motdSeen(id, rev).catch((err: unknown) => {
      console.warn("motd seen", err);
    });
  }

  async save(api: Api, channel: Channel, meId: number, text: string, requireAck: boolean): Promise<void> {
    const m = await withNewestKey(api, channel.id, async () =>
      api.setMotd(channel.id, await motdContent(keyringOf(api), channel, meId, text), requireAck),
    );
    this.#seen = m.rev;
    this.value = {
      rev: m.rev,
      text,
      signature: channel.landing ? "unsigned" : "valid",
      author: m.author,
      updatedAt: m.updated_at,
      requireAck,
    };
    this.shown = true;
  }

  async clear(api: Api, channelId: number): Promise<void> {
    await api.clearMotd(channelId);
    this.value = null;
    this.shown = false;
  }
}
