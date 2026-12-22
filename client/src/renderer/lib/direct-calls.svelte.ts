// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// 1:1 calls in direct-message channels: the caller joins the channel's call and rings the peer; joining answers.

import { ApiError, type Channel, type DirectCall } from "./api";
import { keyringOf } from "./keyring.svelte";
import type { MainContext } from "./main-context";
import { messageContent } from "./outgoing";
import { sounds } from "./sounds.svelte";
import type { Voice } from "./voice.svelte";

/** Server: ringFor. */
const ringMs = 30_000;
/** Ringing stopped, peer not in the call yet: this long before it counts as declined. */
const answerGraceMs = 5000;
/** Pause between two ring sounds. */
const ringPauseMs = 1500;

/** Messages the caller leaves when nobody answers; shown as a note. */
const missedText = { voice: "<call:missed>", video: "<call:missed-video>" } as const;

/** The note a message stands for (i18n key); null: an ordinary message. */
export function callNote(text: string): "call.missed" | "call.missedVideo" | null {
  if (text === missedText.voice) return "call.missed";
  if (text === missedText.video) return "call.missedVideo";
  return null;
}

interface Options {
  voice: Voice;
  /** Joins the channel's call; camera: turn the camera on once in. */
  join: (c: Channel, camera: boolean) => Promise<void>;
  leave: () => Promise<void>;
  /** This server's view is the shown one (sounds). */
  active: () => boolean;
  /** A call started ringing here. */
  onRing: (call: DirectCall) => void;
}

interface Outgoing {
  channel: Channel;
  peer: number;
  video: boolean;
  /** Joined the call; before, not being in it means nothing. */
  joined: boolean;
}

export class DirectCalls {
  /** Ringing calls of the own account. */
  list = $state.raw<DirectCall[]>([]);
  /** The call this client placed, until answered or given up. */
  outgoing = $state.raw<Outgoing | null>(null);
  /** An answered call; it ends when the peer, once seen, leaves. */
  #talking = $state.raw<{ channelId: number; peer: number; seen: boolean } | null>(null);
  #leftTimer: ReturnType<typeof setTimeout> | undefined;
  readonly #ctx: MainContext;
  readonly #o: Options;
  #missedTimer: ReturnType<typeof setTimeout> | undefined;
  #graceTimer: ReturnType<typeof setTimeout> | undefined;
  #looping = false;

  constructor(ctx: MainContext, o: Options) {
    this.#ctx = ctx;
    this.#o = o;
  }

  /** Calls ringing for the own account. */
  readonly incoming = $derived(this.list.filter((c) => c.callee_id === this.#ctx.me.user.id));

  /** The outgoing call still rings at the other end. */
  readonly dialing = $derived(this.outgoing !== null && !this.#peerIn(this.outgoing));

  async refresh(): Promise<void> {
    const before = this.list;
    this.list = await this.#ctx.api.directCalls();
    for (const c of this.incoming) if (!before.some((b) => b.channel_id === c.channel_id)) this.#o.onRing(c);
    this.check();
    this.ring();
  }

  /** Rings the peer and joins the call. */
  async start(c: Channel, video: boolean): Promise<void> {
    const peer = c.peer?.id;
    if (peer === undefined) return;
    try {
      await this.#ctx.api.ring(c.id, video);
    } catch (err) {
      // The peer rings us at the same time: joining answers.
      if (!(err instanceof ApiError && err.code === "call_ringing")) throw err;
    }
    this.#end();
    const o: Outgoing = { channel: c, peer, video, joined: false };
    this.outgoing = o;
    this.#missedTimer = setTimeout(() => void this.#missed(), ringMs);
    this.#loop();
    await this.#o.join(c, video);
    if (this.outgoing !== o) return;
    if (this.#o.voice.channel?.id === c.id) this.outgoing = { ...o, joined: true };
    else this.hangUp();
  }

  async accept(call: DirectCall, camera: boolean): Promise<void> {
    const c = this.#ctx.channels.find((x) => x.id === call.channel_id);
    if (!c) return;
    this.list = this.list.filter((x) => x !== call);
    await this.#o.join(c, camera);
    if (this.#o.voice.channel?.id === c.id) this.#talking = { channelId: c.id, peer: call.caller_id, seen: false };
  }

  async decline(call: DirectCall): Promise<void> {
    this.list = this.list.filter((x) => x !== call);
    await this.#ctx.api.stopRing(call.channel_id);
  }

  /** Left the call before an answer: stop the ringing. */
  hangUp(): void {
    const o = this.outgoing;
    if (!o) return;
    this.#end();
    void this.#ctx.api.stopRing(o.channel.id).catch(() => undefined);
  }

  /** After a change to the list or the call: answered, declined or left. */
  check(): void {
    this.#checkTalking();
    const o = this.outgoing;
    if (!o) return;
    if (!o.joined) return;
    if (this.#o.voice.channel?.id !== o.channel.id) {
      this.hangUp();
      return;
    }
    if (this.#peerIn(o)) {
      this.#end();
      this.#talking = { channelId: o.channel.id, peer: o.peer, seen: true };
      return;
    }
    const ringing = this.list.some((c) => c.channel_id === o.channel.id);
    if (!ringing && this.#graceTimer === undefined) {
      this.#graceTimer = setTimeout(() => {
        this.#graceTimer = undefined;
        if (this.outgoing === o && !this.#peerIn(o)) {
          this.#end();
          void this.#o.leave();
        }
      }, answerGraceMs);
    }
  }

  #peerIn(o: { channel: Channel; peer: number }): boolean {
    return this.#present(o.channel.id, o.peer);
  }

  #present(channelId: number, peer: number): boolean {
    return this.#o.voice.channel?.id === channelId && this.#o.voice.members.some((m) => m.identity === String(peer));
  }

  /** The peer hung up: the call ends here too. */
  #checkTalking(): void {
    const tk = this.#talking;
    if (!tk) return;
    if (this.#o.voice.channel?.id !== tk.channelId) {
      this.#talking = null;
      clearTimeout(this.#leftTimer);
      this.#leftTimer = undefined;
      return;
    }
    const present = this.#present(tk.channelId, tk.peer);
    if (present) {
      clearTimeout(this.#leftTimer);
      this.#leftTimer = undefined;
      if (!tk.seen) this.#talking = { ...tk, seen: true };
      return;
    }
    if (!tk.seen || this.#leftTimer !== undefined) return;
    this.#leftTimer = setTimeout(() => {
      this.#leftTimer = undefined;
      if (this.#talking === tk && !this.#present(tk.channelId, tk.peer)) {
        this.#talking = null;
        void this.#o.leave();
      }
    }, answerGraceMs);
  }

  /** Nobody answered: leave a note, leave the call. */
  async #missed(): Promise<void> {
    const o = this.outgoing;
    if (!o || this.#peerIn(o)) return;
    this.#end();
    void this.#ctx.api.stopRing(o.channel.id).catch(() => undefined);
    await this.#o.leave();
    const ring = keyringOf(this.#ctx.api);
    if (!ring.current(o.channel.id)) await ring.load(o.channel.id);
    const content = await messageContent(ring, o.channel, this.#ctx.me.user.id, o.video ? missedText.video : missedText.voice);
    await this.#ctx.api.postMessage(o.channel.id, content);
  }

  #end(): void {
    clearTimeout(this.#missedTimer);
    clearTimeout(this.#graceTimer);
    this.#missedTimer = undefined;
    this.#graceTimer = undefined;
    this.outgoing = null;
  }

  /** Rings while a call rings here: incoming or outgoing. */
  #loop(): void {
    if (this.#looping) return;
    this.#looping = true;
    void (async () => {
      for (;;) {
        const event = this.incoming.length > 0 ? "call-ring" : this.dialing ? "call-dial" : null;
        if (!event) break;
        if (this.#o.active()) await sounds.playToEnd(event);
        await new Promise((resolve) => setTimeout(resolve, ringPauseMs));
      }
      this.#looping = false;
    })();
  }

  /** Starts the ring sound when something rings (from an effect). */
  ring(): void {
    if (this.incoming.length > 0 || this.dialing) this.#loop();
  }
}
