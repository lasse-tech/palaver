// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { LayoutSetting } from "../../shared/bridge";
import { settings } from "./settings.svelte";

/** Saves a change to the window layout. */
export function saveLayout(change: Partial<LayoutSetting>): void {
  settings.update({ layout: { ...settings.current.layout, ...change } }).catch((err: unknown) => {
    console.warn("save layout", err);
  });
}
