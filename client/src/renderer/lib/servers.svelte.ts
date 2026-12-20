// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Several servers at once (#135): what each signed-in server's view reports to the app, and the one call.

import type { Presence } from "./api";
import type { SettingsArea } from "./settings.svelte";
import type { Voice } from "./voice.svelte";

/** A signed-in server as the rail and the tray see it; its Main fills in the values and actions. */
export class ServerLink {
  readonly server: string;
  /** The server's name; "" until known. */
  name = $state("");
  iconVersion = $state<number | null>(null);
  /** The picture as kept on this device (lib/server-faces.ts): shown while it cannot be fetched (signed out). */
  savedIcon = $state<string | null>(null);
  /** Signed in, but the key is not unlocked on this device: no view, so no menu actions. */
  locked = $state(false);
  /** Signed out: stays in the rail, shows its sign-in; its menu only removes it. */
  signedOut = $state(false);
  /** Unread messages over all channels. */
  unread = $state(0);
  /** Channels with notified messages still unread (mentions and direct messages, as the notify setting says). */
  alerts = $state(0);
  /** The status last reported to this server. */
  presence = $state<Presence>("online");
  /** Marks every channel read. */
  markAllRead: () => Promise<void> = () => Promise.resolve();
  /** Opens the settings in an area. */
  openSettings: (area: SettingsArea) => void = () => undefined;
  /** Shows the code that signs the phone in to this server. */
  showPhoneCode: () => void = () => undefined;
  /** Asks to sign out (confirmation in the view). */
  signOut: () => void = () => undefined;

  constructor(server: string) {
    this.server = server;
  }

  /** The address without the scheme. */
  get host(): string {
    return this.server.replace(/^https?:\/\//, "");
  }
}

/** The running call as other servers' views show it. */
export interface CallHolder {
  readonly server: string;
  readonly voice: Voice;
  /** "channel · server". */
  label: () => string;
  canSpeak: () => boolean;
  canHear: () => boolean;
  /** Leaves the call. */
  leave: () => Promise<void>;
  /** Shows the call: its server, then its stage. */
  open: () => void;
}

/** Only one call over all servers: joining one ends the other. */
class Calls {
  holder = $state<CallHolder | null>(null);

  /** Claims run one after the other: two quick joins must not both see the same previous holder. */
  private queue: Promise<void> = Promise.resolve();

  /**
   * A view joins a call: the call on another server ends first. A failing leave aborts the claim and
   * the previous holder stays (the error reaches the caller).
   */
  claim(next: CallHolder): Promise<void> {
    const turn = this.queue.then(async () => {
      const before = this.holder;
      if (before && before.server !== next.server) await before.leave();
      this.holder = next;
    });
    this.queue = turn.catch(() => undefined);
    return turn;
  }

  /** A view's call ended. */
  release(server: string): void {
    if (this.holder?.server === server) this.holder = null;
  }
}

export const calls = new Calls();
