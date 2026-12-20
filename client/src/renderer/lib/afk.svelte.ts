// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import { untrack } from "svelte";

import type { AfkSetting, Channel } from "./api";
import type { MainContext } from "./main-context";
import type { Voice } from "./voice.svelte";

/** After a move to the AFK channel, or a disconnect by the voice timeout. */
export type AfkNotice = { kind: "moved" | "moderator"; channel: string } | { kind: "timeout" };

/** Joins a voice channel; quiet: no join sound. */
export type JoinVoice = (c: Channel, quiet?: boolean) => Promise<void>;

/** The AFK channel: idle moves, the server's voice timeout, and their notices. */
export class AfkWatch {
  /** Where idle members go; null: nowhere. */
  setting = $state<AfkSetting | null>(null);
  /** The server's voice timeout. */
  timeoutMinutes = $state(60);
  notice = $state<AfkNotice | null>(null);

  readonly #ctx: MainContext;
  readonly #voice: Voice;
  readonly #join: JoinVoice;
  /** AFK channel of a failed move; retried once the connection is back. */
  #pending = $state<number | null>(null);
  #attempts = 0;

  constructor(ctx: MainContext, voice: Voice, join: JoinVoice) {
    this.#ctx = ctx;
    this.#voice = voice;
    this.#join = join;

    // Idle for the AFK minutes, or screen locked / asleep (desktop): move to the AFK channel.
    $effect(() => {
      const system = window.palaver.systemIdle;
      const check = async (away: boolean): Promise<void> => {
        const a = this.setting;
        const current = voice.channel;
        if (a?.channel_id == null || !current || current.id === a.channel_id || voice.connecting) return;
        const target = this.#ctx.channels.find((c) => c.id === a.channel_id);
        if (!target || !this.#ctx.canIn(target, "connect")) return;
        if (!away) {
          const idle = (await this.awaySeconds()) ?? 0;
          if (idle < a.minutes * 60 && !(await system?.locked())) return;
        }
        await this.#join(target, true);
        if (voice.channel?.id === target.id) this.notice = { kind: "moved", channel: target.name };
        else if (voice.channel === null) {
          this.#pending = target.id;
          this.#attempts = 0;
        }
      };
      const timer = setInterval(() => {
        void this.#retry();
        void check(false);
      }, 30_000);
      const off = system?.onAway(() => void check(true));
      return () => {
        clearInterval(timer);
        off?.();
      };
    });

    // Failed move: retry on reconnect.
    $effect(() => {
      if (this.#ctx.events.connected) untrack(() => void this.#retry());
    });

    // Notices go once the user is elsewhere by choice.
    $effect(() => {
      const id = voice.channel?.id;
      untrack(() => {
        if (id !== undefined) this.#pending = null;
        if (this.notice?.kind === "moved" && id !== this.setting?.channel_id) this.notice = null;
        if (this.notice?.kind === "moderator" && id === undefined) this.notice = null;
        if (this.notice?.kind === "timeout" && id !== undefined) this.notice = null;
      });
    });
  }

  /** The call is in the AFK channel: no audio there. */
  readonly silent = $derived.by(() => this.#voice.channel !== null && this.#voice.channel.id === this.setting?.channel_id);

  /**
   * Seconds away: no input on the machine (desktop) or sound and mic off in
   * a call, the longer; undefined where nothing tells.
   */
  async awaySeconds(): Promise<number | undefined> {
    const quiet = this.#voice.channel ? this.#voice.quietSeconds() : undefined;
    if (!window.palaver.systemIdle) return quiet;
    return Math.max(await window.palaver.idleSeconds(), quiet ?? 0);
  }

  /** Retries a failed move to the AFK channel; gives up after 3 attempts. */
  async #retry(): Promise<void> {
    const id = this.#pending;
    const voice = this.#voice;
    if (id === null || this.#voice.channel || voice.connecting || !this.#ctx.events.connected) return;
    const target = this.#ctx.channels.find((c) => c.id === id);
    if (!target || !this.#ctx.canIn(target, "connect")) {
      this.#pending = null;
      return;
    }
    this.#attempts++;
    await this.#join(target, true);
    if (voice.channel?.id === target.id) {
      this.#pending = null;
      this.notice = { kind: "moved", channel: target.name };
    } else if (voice.channel === null && this.#attempts < 3) this.#pending = id;
    else this.#pending = null;
  }

  /** A moderator moved the call: follow it. */
  followMove(target: Channel): void {
    void this.#join(target, target.id === this.setting?.channel_id).then(() => {
      if (this.#voice.channel?.id === target.id) this.notice = { kind: "moderator", channel: target.name };
    });
  }
}
