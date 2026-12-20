// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Shared minutes (#120): one Yjs document per running minutes, synced encrypted.
// Edits: REST out, event socket in; cursors: socket only, unstored.

import * as decoding from "lib0/decoding";
import { SvelteMap } from "svelte/reactivity";
import { applyAwarenessUpdate, Awareness, encodeAwarenessUpdate, modifyAwarenessUpdate } from "y-protocols/awareness";
import * as Y from "yjs";

import { type Api, ApiError, type Channel, type MinutesInfo, type MinutesUpdate } from "./api";
import { decryptMinutes, encryptMinutes, fromBase64, toBase64 } from "./e2ee";
import type { EventStream, ServerEvent } from "./events.svelte";
import { type Keyring, keyringOf } from "./keyring.svelte";

/** Max delay before sending own edits, in ms. */
const flushMs = 150;
/** Min interval between own cursor reports, in ms. */
const awarenessMs = 100;
/** Retry delay after a failed send, doubling up to retryMaxMs. */
const retryMs = 1000;
const retryMaxMs = 15_000;
/** Unsent edits older than this set `behind`, in ms. */
const behindMs = 1500;
/** Loaded update count that triggers compaction. */
const compactAfter = 300;
/** The server's page size (minutesPage). */
const page = 1000;

/** Origin of changes from others. */
const remote = Symbol("remote");

/** loading: stored state pending; syncing: own edits unsent. */
export type MinutesStatus = "loading" | "synced" | "syncing";

export interface MinutesWriter {
  id: number;
  name: string;
  /** Collaboration colour 1–6 (token peer-n). */
  peer: number;
  self: boolean;
}

/** A user's collaboration colour, 1–6. */
function peerOf(userId: number): number {
  return (userId % 6) + 1;
}

/** The ids of the clients an awareness update speaks for. */
function awarenessClients(update: Uint8Array): number[] {
  const d = decoding.createDecoder(update);
  const ids: number[] = [];
  for (let n = decoding.readVarUint(d); n > 0; n--) {
    ids.push(decoding.readVarUint(d));
    decoding.readVarUint(d); // clock
    decoding.readVarString(d); // state
  }
  return ids;
}

export interface MinutesSyncOptions {
  api: Api;
  events: EventStream;
  channel: Channel;
  info: MinutesInfo;
  me: { id: number; name: string };
  /** Has speak in the channel: may write. */
  canWrite: boolean;
  /** A member's display name by account id. */
  nameOf: (userId: number) => string;
  /** Called when the minutes are gone. */
  onGone: () => void;
}

export class MinutesSync {
  status = $state<MinutesStatus>("loading");
  /** Who has the minutes open to write, self first. */
  writers = $state<MinutesWriter[]>([]);
  /** Problem to show; empty: none. */
  problem = $state<"" | "no_key" | "full">("");
  /** Own edits have waited longer than behindMs. */
  behind = $state(false);

  readonly doc = new Y.Doc();
  readonly awareness = new Awareness(this.doc);
  readonly info: MinutesInfo;
  readonly canWrite: boolean;

  readonly #o: MinutesSyncOptions;
  #pending: Uint8Array[] = [];
  #flushTimer: ReturnType<typeof setTimeout> | undefined;
  #sending = false;
  #retry = retryMs;
  /** ID of the last applied stored update. */
  #known = 0;
  #fetching: Promise<void> = Promise.resolve();
  #awarenessTimer: ReturnType<typeof setTimeout> | undefined;
  #behindTimer: ReturnType<typeof setTimeout> | undefined;
  /** Account per cursor client ID (first come). */
  readonly #clientAuthor = new SvelteMap<number, number>();
  #off: (() => void) | null = null;
  #closed = false;

  constructor(o: MinutesSyncOptions) {
    this.#o = o;
    this.info = o.info;
    this.canWrite = o.canWrite;
  }

  get channel(): number {
    return this.#o.channel.id;
  }

  get text(): Y.Text {
    return this.doc.getText("markdown");
  }

  start(): void {
    this.doc.on("update", (update: Uint8Array, origin: unknown) => {
      if (origin === remote || !this.canWrite || this.#closed) return;
      this.#pending.push(update);
      this.status = "syncing";
      this.#behindTimer ??= setTimeout(() => {
        this.#behindTimer = undefined;
        if (this.#pending.length > 0) this.behind = true;
      }, behindMs);
      this.#schedule(flushMs);
    });
    if (this.canWrite) {
      const { id, name } = this.#o.me;
      this.awareness.setLocalStateField("user", { id, name, ...this.#colours(id) });
    } else {
      this.awareness.setLocalState(null);
    }
    this.awareness.on("update", ({ added, updated, removed }: AwarenessChange, origin: unknown) => {
      this.#writers();
      if (origin === remote) return;
      const mine = [...added, ...updated, ...removed].includes(this.doc.clientID);
      if (mine) this.#sendAwareness(false);
    });
    this.#writers();
    this.#off = this.#o.events.on((e) => {
      this.#event(e);
    });
    this.#fetch();
    this.#sendAwareness(false);
  }

  /** Stops syncing, withdraws the cursor, drops the document. */
  close(): void {
    if (this.#closed) return;
    this.#closed = true;
    this.awareness.setLocalState(null);
    this.#sendAwareness(true);
    this.#off?.();
    clearTimeout(this.#flushTimer);
    clearTimeout(this.#awarenessTimer);
    clearTimeout(this.#behindTimer);
    this.awareness.destroy();
    this.doc.destroy();
  }

  /** Sends pending edits at once. */
  async flushNow(): Promise<void> {
    clearTimeout(this.#flushTimer);
    this.#flushTimer = undefined;
    await this.#flush();
  }

  /** Not closed. */
  #open(): boolean {
    return !this.#closed;
  }

  #colours(userId: number): { color: string; colorLight: string } {
    const color = `var(--peer-${String(peerOf(userId))})`;
    return { color, colorLight: `color-mix(in srgb, ${color} 28%, transparent)` };
  }

  #writers(): void {
    const me = this.#o.me.id;
    const list: MinutesWriter[] = this.canWrite ? [{ id: me, name: this.#o.me.name, peer: peerOf(me), self: true }] : [];
    for (const [client, state] of this.awareness.getStates()) {
      const author = client === this.doc.clientID ? me : this.#clientAuthor.get(client);
      if (author === undefined || list.some((w) => w.id === author) || !("user" in state)) continue;
      list.push({ id: author, name: this.#o.nameOf(author), peer: peerOf(author), self: false });
    }
    this.writers = list;
  }

  #event(e: ServerEvent): void {
    const { channel } = this;
    switch (e.type) {
      case "hello":
        // Reconnected: refetch, resend cursor.
        this.#fetch();
        this.#sendAwareness(false);
        break;
      case "keys":
        if (e.channel_id === channel && this.problem === "no_key") this.#fetch();
        break;
      case "minutes_update":
        if (e.channel_id !== channel || e.minutes_id !== this.info.id) break;
        if (e.body !== undefined && e.key_version !== undefined) {
          void this.#apply(e.author, e.key_version, fromBase64(e.body));
        } else {
          this.#fetch();
        }
        break;
      case "minutes_awareness":
        if (e.channel_id === channel && e.minutes_id === this.info.id) {
          void this.#applyAwareness(e.author, e.key_version, fromBase64(e.body));
        }
        break;
      default:
        break;
    }
  }

  get #ring(): Keyring {
    return keyringOf(this.#o.api);
  }

  /** The channel key of a version, loading the channel's keys once if needed. */
  async #key(version: number): Promise<CryptoKey | undefined> {
    const key = this.#ring.key(this.channel, version);
    if (key) return key;
    await this.#ring.load(this.channel);
    return this.#ring.key(this.channel, version);
  }

  /** Applies an update of someone's; false if it cannot be read (no key). */
  async #apply(author: number, version: number, body: Uint8Array<ArrayBuffer>): Promise<boolean> {
    const key = await this.#key(version);
    if (!key) return false;
    try {
      const update = await decryptMinutes(key, { channel: this.channel, minutes: this.info.id, author, version }, body);
      if (this.#open()) Y.applyUpdate(this.doc, update, remote);
    } catch (err) {
      // Wrong minutes or tampered: skipped.
      console.warn("minutes update does not open", err);
    }
    return true;
  }

  /** When cursors last asked for a key load; cursors come often, keys rarely change. */
  #awarenessLoadAt = 0;

  async #applyAwareness(author: number, version: number, body: Uint8Array<ArrayBuffer>): Promise<void> {
    if (author === this.#o.me.id && !this.canWrite) return;
    let key = this.#ring.key(this.channel, version);
    // A rotation: load the new key, at most every five seconds.
    if (!key && Date.now() - this.#awarenessLoadAt > 5000) {
      this.#awarenessLoadAt = Date.now();
      key = await this.#key(version);
    }
    if (!key || this.#closed) return;
    let update: Uint8Array;
    try {
      update = await decryptMinutes(key, { channel: this.channel, minutes: this.info.id, author, version }, body, true);
    } catch (err) {
      console.warn("minutes cursor does not open", err);
      return;
    }
    // Rejects reports for clients owned by another author.
    let newcomer = false;
    for (const client of awarenessClients(update)) {
      if (client === this.doc.clientID) return;
      const owner = this.#clientAuthor.get(client);
      if (owner !== undefined && owner !== author) return;
      newcomer ||= owner === undefined;
      this.#clientAuthor.set(client, author);
    }
    // New client: resend own cursor.
    if (newcomer) this.#sendAwareness(false);
    const named = modifyAwarenessUpdate(update, (state: unknown) =>
      typeof state === "object" && state !== null
        ? { ...state, user: { id: author, name: this.#o.nameOf(author), ...this.#colours(author) } }
        : state,
    );
    if (this.#open()) applyAwarenessUpdate(this.awareness, named, remote);
  }

  /** Fetches the stored updates after the known ones, one fetch at a time. */
  #fetch(): void {
    this.#fetching = this.#fetching.then(() => this.#fetchNow()).catch((err: unknown) => {
      if (err instanceof ApiError && err.code === "minutes_not_found") {
        this.#o.onGone();
        return;
      }
      console.warn("minutes fetch", err);
    });
  }

  async #fetchNow(): Promise<void> {
    if (this.#closed) return;
    const { api } = this.#o;
    await this.#ring.ensure(this.#o.channel);
    let loaded = 0;
    for (;;) {
      const updates: MinutesUpdate[] = await api.minutesUpdates(this.channel, this.info.id, this.#known);
      for (const u of updates) {
        if (!(await this.#apply(u.author, u.key_version, fromBase64(u.body)))) {
          // No key yet; retried on "keys".
          this.problem = "no_key";
          return;
        }
        this.#known = u.id;
      }
      loaded += updates.length;
      if (updates.length < page || !this.#open()) break;
    }
    if (this.problem === "no_key") this.problem = "";
    if (this.status === "loading") {
      this.status = this.#pending.length > 0 ? "syncing" : "synced";
      // Resends the cursor now that the key is there.
      this.#sendAwareness(false);
    }
    if (loaded > compactAfter && this.canWrite) await this.#compact();
  }

  /** Replaces the stored updates known so far with the merged state. */
  async #compact(): Promise<void> {
    const cur = this.#ring.current(this.channel);
    if (!cur || this.#known === 0 || this.#closed) return;
    const at = { channel: this.channel, minutes: this.info.id, author: this.#o.me.id, version: cur.version };
    const body = await encryptMinutes(cur.key, at, Y.encodeStateAsUpdate(this.doc));
    await this.#o.api.compactMinutes(this.channel, this.info.id, this.#known, cur.version, body);
  }

  #schedule(ms: number): void {
    if (this.#flushTimer !== undefined || this.#closed) return;
    this.#flushTimer = setTimeout(() => {
      this.#flushTimer = undefined;
      void this.#flush();
    }, ms);
  }

  /** Sends the waiting own edits as one update. */
  async #flush(): Promise<void> {
    if (this.#sending || this.#pending.length === 0 || this.#closed) return;
    this.#sending = true;
    const count = this.#pending.length;
    let wait = 0;
    try {
      const { api } = this.#o;
      await this.#ring.ensure(this.#o.channel);
      const cur = this.#ring.current(this.channel);
      if (!cur) {
        this.problem = "no_key";
        wait = this.#backoff();
        return;
      }
      const at = { channel: this.channel, minutes: this.info.id, author: this.#o.me.id, version: cur.version };
      const body = await encryptMinutes(cur.key, at, Y.mergeUpdates(this.#pending.slice(0, count)));
      await api.addMinutesUpdate(this.channel, this.info.id, cur.version, body);
      this.#pending.splice(0, count);
      this.#retry = retryMs;
      if (this.problem !== "") this.problem = "";
    } catch (err) {
      wait = await this.#failed(err);
    } finally {
      this.#sending = false;
      if (this.#open()) {
        if (this.#pending.length > 0) {
          this.#schedule(wait || flushMs);
        } else {
          if (this.status === "syncing") this.status = "synced";
          this.behind = false;
        }
      }
    }
  }

  /** Handles a failed send; returns how long to wait before the next try. */
  async #failed(err: unknown): Promise<number> {
    const code = err instanceof ApiError ? err.code : "";
    switch (code) {
      case "key_version_stale":
        await this.#ring.load(this.channel);
        return flushMs;
      case "minutes_full":
        try {
          await this.#compact();
          return flushMs;
        } catch {
          this.problem = "full";
          return this.#backoff();
        }
      case "minutes_not_found":
        this.#pending = [];
        this.#o.onGone();
        return 0;
      default:
        // Edits kept; retried.
        return this.#backoff();
    }
  }

  #backoff(): number {
    const wait = this.#retry;
    this.#retry = Math.min(this.#retry * 2, retryMaxMs);
    return wait;
  }

  /** Reports the own cursor, throttled; now: at once. */
  #sendAwareness(now: boolean): void {
    if (!this.canWrite) return;
    if (!now) {
      if (this.#awarenessTimer !== undefined) return;
      this.#awarenessTimer = setTimeout(() => {
        this.#awarenessTimer = undefined;
        this.#sendAwareness(true);
      }, awarenessMs);
      return;
    }
    const cur = this.#ring.current(this.channel);
    if (!cur) return;
    const update = encodeAwarenessUpdate(this.awareness, [this.doc.clientID]);
    const at = { channel: this.channel, minutes: this.info.id, author: this.#o.me.id, version: cur.version };
    void encryptMinutes(cur.key, at, update, true).then((body) => {
      this.#o.events.sendMinutesAwareness(this.channel, this.info.id, cur.version, toBase64(body));
    });
  }
}

interface AwarenessChange {
  added: number[];
  updated: number[];
  removed: number[];
}
