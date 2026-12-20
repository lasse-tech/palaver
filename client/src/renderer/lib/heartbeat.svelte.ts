// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { Presence } from "./api";
import type { MainContext } from "./main-context";
import { currentStatus, heartbeatMs } from "./presence";
import { settings } from "./settings.svelte";

/** The game being played, if shared (desktop, Linux for now). */
async function playing(share: boolean): Promise<string | null> {
  if (!share || !window.palaver.currentGame) return null;
  return window.palaver.currentGame().catch(() => null);
}

/** Reports the status now, on every settings change and every heartbeatMs; silence counts as offline. */
export class Heartbeat {
  /** The status last reported. */
  reported = $state<Presence>("online");

  /** awaySeconds: idle time for the voice timeout; onFirst: after the first report (not while pending). */
  constructor(ctx: MainContext, awaySeconds: () => Promise<number | undefined>, onFirst: () => Promise<void>) {
    $effect(() => {
      const setting = settings.current.status;
      const share = settings.current.shareGame;
      let first = !ctx.me.user.pending;
      const beat = (): void => {
        currentStatus(setting)
          .then(async (status) => {
            this.reported = status;
            const idle = await awaySeconds();
            const activity = (await playing(share)) ?? undefined;
            return ctx.events.sendPresence(status, idle, activity) ? undefined : ctx.api.setPresence(status, idle, activity);
          })
          .then(async () => {
            if (!first) return;
            first = false;
            await onFirst();
          })
          .catch((err: unknown) => {
            console.warn("presence", err);
          });
      };
      beat();
      const timer = setInterval(beat, heartbeatMs);
      return () => {
        clearInterval(timer);
      };
    });
  }
}
