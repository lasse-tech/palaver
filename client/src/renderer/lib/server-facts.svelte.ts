// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

import type { AfkWatch } from "./afk.svelte";
import type { Api } from "./api";
import { type HeaderTemplate, isHeaderTemplate } from "./header";

/** The server's name, picture and head for the sidebar; the window title follows the shown server (App). */
export class ServerFacts {
  /** Empty until loaded. */
  name = $state("");
  /** Line under the name; "" when unset. */
  subtitle = $state("");
  iconVersion = $state<number | null>(null);
  header = $state<HeaderTemplate>("calm");

  /** Loads the facts, and the AFK setting into afk. */
  load(api: Api, afk: AfkWatch): void {
    api
      .serverInfo()
      .then((info) => {
        this.iconVersion = info.stats.icon_version;
        this.name = info.name;
        this.subtitle = info.subtitle ?? "";
        if (isHeaderTemplate(info.header)) this.header = info.header;
        afk.setting = info.afk ?? null;
        afk.timeoutMinutes = info.voice_timeout_minutes ?? afk.timeoutMinutes;
      })
      .catch((err: unknown) => {
        console.warn("server info", err);
      });
  }
}
