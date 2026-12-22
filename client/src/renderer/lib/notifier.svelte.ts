// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import { SvelteMap } from "svelte/reactivity";

import { pendingTarget } from "../../shared/bridge";
import type { Channel, User } from "./api";
import { openText } from "./content";
import { t } from "./i18n.svelte";
import { keyringOf } from "./keyring.svelte";
import { callNote } from "./direct-calls.svelte";
import type { MainContext } from "./main-context";
import { plainText } from "./markdown";
import { parse } from "./markup";
import { settings } from "./settings.svelte";
import { sounds } from "./sounds.svelte";

export interface NotifierOptions {
  /** The user sees this channel's messages right now. */
  looking: (c: Channel) => boolean;
  /** The joined voice channel's id. */
  voiceId: () => number | undefined;
  /** Opens a channel (notification clicked). */
  open: (c: Channel) => void;
  /** Opens the queue of waiting accounts (notification clicked). */
  openPending: () => void;
}

/** Message and waiting-account notifications (desktop, web, Android) and the tray's unread dot. */
export class Notifier {
  /** Newest message per channel already considered. */
  readonly #notified = new SvelteMap<number, number>();
  /** Channel → newest message notified of. */
  readonly #alerted = new SvelteMap<number, number>();
  /** Desktop notifications on screen, by tag. */
  readonly #shown = new SvelteMap<string, Notification>();
  /** Waiting accounts already considered; null before the first check. */
  #pending: readonly number[] | null = null;
  readonly #ctx: MainContext;
  readonly #o: NotifierOptions;

  constructor(ctx: MainContext, o: NotifierOptions) {
    this.#ctx = ctx;
    this.#o = o;
  }

  /** Channels with a notified message still unread. */
  readonly alerts = $derived(
    [...this.#alerted].filter(([id, messageId]) => {
      const c = this.#ctx.channels.find((ch) => ch.id === id);
      return c !== undefined && (c.last_read_id ?? 0) < messageId;
    }).length,
  );

  /** Notifies of messages that arrived since the last check; none on the first. */
  async notifyNew(): Promise<void> {
    const ctx = this.#ctx;
    const me = ctx.me.user.id;
    const first = this.#notified.size === 0;
    for (const c of ctx.channels) {
      if (c.kind === "voice" && this.#o.voiceId() !== c.id) continue;
      const last = c.last_message_id ?? 0;
      const seen = this.#notified.get(c.id);
      this.#notified.set(c.id, last);
      if (first || seen === undefined || last <= seen) continue;
      if (this.#o.looking(c)) continue;
      const mode = settings.current.notify;
      if (mode === "off" || settings.current.status === "dnd") continue;
      const direct = c.direct;
      if (!c.landing && !keyringOf(ctx.api).current(c.id)) await keyringOf(ctx.api).load(c.id);
      const fresh = (await ctx.api.messages(c.id, { limit: 20 })).filter((m) => m.id > seen && m.author?.id !== me);
      for (const m of fresh) {
        const opened = await openText(keyringOf(ctx.api), c, m);
        if (opened === null) continue;
        const note = callNote(opened);
        const text = note ? t(note) : opened;
        const repliesToMe = m.reply_to?.author?.id === me;
        if (mode === "mentions" && !direct && !repliesToMe && !parse(text, ctx.members, me).mentionsMe) continue;
        const files = m.attachments?.length ?? 0;
        this.#show(c, m.author?.display_name ?? "", text || (files > 0 ? t("file.notification") : ""));
        sounds.play(direct || repliesToMe || parse(text, ctx.members, me).mentionsMe ? "mention" : "message");
        this.#alerted.set(c.id, Math.max(this.#alerted.get(c.id) ?? 0, m.id));
      }
    }
  }

  /** Admins: notifies of accounts that started waiting since the last check; none on the first. */
  pendingAccounts(users: User[]): void {
    const known = this.#pending;
    this.#pending = users.map((u) => u.id);
    if (known === null) return;
    const fresh = users.filter((u) => !known.includes(u.id));
    if (fresh.length === 0 || settings.current.notify === "off" || settings.current.status === "dnd") return;
    const title = t("notify.pending");
    const body = fresh.map((u) => u.display_name).join(", ");
    sounds.play("mention");
    // Android: native; the tap comes back through onOpenChannel with pendingTarget.
    if (window.palaver.notify) {
      void window.palaver.notify({ server: this.#ctx.api.server, channel: pendingTarget }, title, body);
      return;
    }
    if (!("Notification" in window)) return;
    const n = new Notification(title, { body, tag: `${this.#ctx.api.server}/pending` });
    n.onclick = () => {
      void window.palaver.focusWindow();
      this.#o.openPending();
    };
  }

  /** An incoming 1:1 call while the window is not in front. */
  incomingCall(c: Channel, title: string, body: string): void {
    if (document.hasFocus()) return;
    if (window.palaver.notify) {
      void window.palaver.notify({ server: this.#ctx.api.server, channel: c.id }, title, body);
      return;
    }
    if (!("Notification" in window)) return;
    const n = new Notification(title, { body, tag: `${this.#ctx.api.server}/call-${String(c.id)}` });
    n.onclick = () => {
      void window.palaver.focusWindow();
      this.#o.open(c);
    };
  }

  #show(c: Channel, author: string, text: string): void {
    const title = c.direct ? t("notify.direct", { author }) : t("notify.title", { author, channel: c.name });
    const plain = plainText(parse(text, this.#ctx.members, this.#ctx.me.user.id).blocks, t("text.deleted"));
    const body = plain.length > 200 ? `${plain.slice(0, 200)}…` : plain;
    // Android: native; taps come back through onOpenChannel.
    if (window.palaver.notify) {
      void window.palaver.notify({ server: this.#ctx.api.server, channel: c.id }, title, body, {
        reply: t("text.reply"),
        replyHint: t("notify.replyHint"),
        read: c.direct ? null : t("notify.markRead"),
      });
      return;
    }
    if (!("Notification" in window)) return;
    // Per server: channel ids repeat across servers.
    const tag = `${this.#ctx.api.server}/channel-${String(c.id)}`;
    const n = new Notification(title, { body, tag });
    this.#shown.set(tag, n);
    n.onclose = () => {
      if (this.#shown.get(tag) === n) this.#shown.delete(tag);
    };
    n.onclick = () => {
      void window.palaver.focusWindow();
      this.#o.open(c);
    };
  }
}
