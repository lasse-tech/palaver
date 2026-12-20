// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import { keyringOf } from "./keyring.svelte";
import type { Channel } from "./api";
import type { MainContext } from "./main-context";

/** Key handout interval without push. */
const shareMs = 60_000;
/** Key handout interval with push ("keys" events trigger it). */
const pushedShareMs = 5 * 60_000;

/** Rotates channel keys where needed and seals them for members who lack them. */
export function shareKeys(ctx: MainContext): void {
  const ring = keyringOf(ctx.api);
  // One channel failing (403, network, key_version_conflict) must not stop the others.
  const one = async (id: number, c: Channel): Promise<void> => {
    try {
      if (!ring.current(id)) await ring.load(id);
      await ring.share(c);
    } catch (err) {
      console.warn("share keys", id, err);
    }
  };
  void (async () => {
    for (const c of ctx.realChannels) {
      if (!c.landing) await one(c.id, c);
    }
  })();
}

/** Publishes the own signing key, then shares channel keys on a timer (docs/e2ee.md); call during component init. */
export function keySharing(ctx: MainContext): void {
  $effect(() => {
    if (ctx.me.user.pending) return;
    const ring = keyringOf(ctx.api);
    ring
      .publishSigningKey()
      .then(() => ring.loadSigningKeys())
      .catch((err: unknown) => {
        console.warn("signing key", err);
      });
    const share = (): void => {
      shareKeys(ctx);
    };
    const first = setTimeout(share, 2000);
    const timer = setInterval(share, ctx.events.connected ? pushedShareMs : shareMs);
    return () => {
      clearTimeout(first);
      clearInterval(timer);
    };
  });
}
