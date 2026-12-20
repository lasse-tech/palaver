// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import { tick } from "svelte";
import { MediaQuery } from "svelte/reactivity";

/** Phone layout: the column shown. */
export type Pane = "nav" | "content" | "members";

/** Left to right as on screen. */
const paneOrder: Record<Pane, number> = { nav: 0, content: 1, members: 2 };

/** Phone layout (narrow windows) and its pane switching. */
export class Panes {
  pane = $state<Pane>("content");
  /** The pane a swipe is bringing in, shown under the current one (lib/pane-swipe.ts). */
  swipe = $state<Pane | null>(null);
  readonly phone = new MediaQuery("width < 700px");
  readonly #reduceMotion = new MediaQuery("prefers-reduced-motion: reduce");

  /** Switches the pane, with change applied alongside; on phones a View Transition slide (forward, back, fade). */
  navigate = (next: Pane, change?: () => void): void => {
    const apply = (): void => {
      change?.();
      this.pane = next;
    };
    if (!this.phone.current || this.#reduceMotion.current || !("startViewTransition" in document)) {
      apply();
      return;
    }
    const from = paneOrder[this.pane];
    const to = paneOrder[next];
    document.documentElement.dataset.slide = to > from ? "forward" : to < from ? "back" : "fade";
    const transition = document.startViewTransition(async () => {
      apply();
      await tick();
    });
    // Aborted on viewport change: animation skipped only.
    transition.finished.catch(() => undefined);
    transition.ready.catch(() => undefined);
  };
}
