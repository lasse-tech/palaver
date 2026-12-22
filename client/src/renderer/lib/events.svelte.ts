// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Server push (#7): one WebSocket per client; events name changes, details via REST.
// Polling while down; full reload after every "hello".

import type { Api, Presence } from "./api";

export type ServerEvent =
  | { type: "hello" }
  | { type: "channels" }
  | { type: "messages"; channel_id: number; rev?: number }
  | { type: "members" }
  | { type: "pending" }
  | { type: "server" }
  | { type: "sounds" }
  | { type: "me" }
  | { type: "keys"; channel_id?: number }
  | { type: "error"; error: string }
  | { type: "voice_timeout"; channel_id?: number }
  | { type: "voice_move"; channel_id: number }
  /** A 1:1 call in a direct-message channel started or stopped ringing. */
  | { type: "call"; channel_id: number }
  /** Minutes started or ended in a voice channel. */
  | { type: "minutes"; channel_id: number; minutes_id: number }
  /** The minutes templates of a voice channel changed. */
  | { type: "minutes_templates"; channel_id: number }
  /** A new update of the minutes (rev: its id); key_version and body unless it is large. */
  | { type: "minutes_update"; channel_id: number; minutes_id: number; rev: number; author: number; key_version?: number; body?: string }
  /** Someone's cursor in the minutes, encrypted. */
  | { type: "minutes_awareness"; channel_id: number; minutes_id: number; author: number; key_version: number; body: string };

type Listener = (event: ServerEvent) => void;

/** Reconnecting waits this long at first, doubling up to maxRetryMs. */
const minRetryMs = 1000;
const maxRetryMs = 30_000;

export class EventStream {
  /** Signed in and receiving events; while false, the UI polls. */
  connected = $state(false);

  readonly #api: Api;
  #listeners: Listener[] = [];
  #socket: WebSocket | null = null;
  #retryMs = minRetryMs;
  #timer: ReturnType<typeof setTimeout> | undefined;
  #stopped = true;

  constructor(api: Api) {
    this.#api = api;
  }

  start(): void {
    if (!this.#stopped) return;
    this.#stopped = false;
    this.#connect();
  }

  stop(): void {
    this.#stopped = true;
    clearTimeout(this.#timer);
    const socket = this.#socket;
    this.#socket = null;
    this.connected = false;
    socket?.close(1000);
  }

  /** Calls listener for every event; returns the unsubscribe function. */
  on(listener: Listener): () => void {
    this.#listeners = [...this.#listeners, listener];
    return () => {
      this.#listeners = this.#listeners.filter((l) => l !== listener);
    };
  }

  /** Reports the user's status over the socket; false if it is down. */
  sendPresence(status: Presence, idle?: number, activity?: string): boolean {
    const socket = this.#socket;
    if (!this.connected || socket?.readyState !== WebSocket.OPEN) return false;
    socket.send(JSON.stringify({ type: "presence", status, idle, activity }));
    return true;
  }

  /** Sends an encrypted cursor report of the minutes; false if the socket is down. */
  sendMinutesAwareness(channel: number, minutes: number, keyVersion: number, body: string): boolean {
    const socket = this.#socket;
    if (!this.connected || socket?.readyState !== WebSocket.OPEN) return false;
    socket.send(JSON.stringify({ type: "minutes_awareness", channel_id: channel, minutes_id: minutes, key_version: keyVersion, body }));
    return true;
  }

  #connect(): void {
    let socket: WebSocket;
    try {
      socket = this.#api.openEvents();
    } catch (err) {
      console.warn("events", err);
      this.#retry();
      return;
    }
    this.#socket = socket;
    socket.addEventListener("message", (m: MessageEvent) => {
      if (this.#socket !== socket || typeof m.data !== "string") return;
      let event: ServerEvent;
      try {
        event = JSON.parse(m.data) as ServerEvent;
      } catch {
        return;
      }
      if (event.type === "hello") {
        this.connected = true;
        this.#retryMs = minRetryMs;
      }
      for (const listener of this.#listeners) listener(event);
    });
    socket.addEventListener("close", () => {
      if (this.#socket !== socket) return;
      this.#socket = null;
      this.connected = false;
      this.#retry();
    });
  }

  /** Reconnects after a growing, slightly random wait. */
  #retry(): void {
    if (this.#stopped) return;
    const wait = this.#retryMs * (0.75 + Math.random() / 2);
    this.#retryMs = Math.min(this.#retryMs * 2, maxRetryMs);
    this.#timer = setTimeout(() => {
      this.#connect();
    }, wait);
  }
}
