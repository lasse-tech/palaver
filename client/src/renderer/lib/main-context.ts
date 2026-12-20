// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { Api, Channel, Guest, Me, Member, Permission } from "./api";
import type { EventStream } from "./events.svelte";

/** Main's state for its helpers; the getters read the current values. */
export interface MainContext {
  readonly api: Api;
  readonly events: EventStream;
  /** The account as shown: member permissions in the member view. */
  readonly me: Me;
  readonly channels: Channel[];
  /** All visible channels, unfiltered by the member view (admin-only ones included). */
  readonly realChannels: Channel[];
  readonly members: Member[];
  /** Guests in visible voice channels (#170). */
  readonly guests: Guest[];
  can: (p: Permission) => boolean;
  /** Permission in a channel, after its overrides. */
  canIn: (c: Channel, p: Permission) => boolean;
  /** Runs an action; a failure shows in the error banner. */
  run: (action: () => Promise<void>) => Promise<void>;
}
