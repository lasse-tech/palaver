// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Localized tray state (src/main/tray.ts).

import type { StatusSetting, TrayState } from "../../shared/bridge";
import type { Presence } from "./api";
import { t } from "./i18n.svelte";

const statuses: StatusSetting[] = ["auto", "idle", "dnd", "invisible"];

/** Tray state; signed out: no status or badge. */
export function trayState(
  signedIn: { status: StatusSetting; presence: Presence; unread: boolean } | null,
  call: TrayState["call"],
): TrayState {
  const presence = signedIn?.presence;
  const badge = presence === undefined ? null : presence === "offline" ? "invisible" : presence;
  const unread = signedIn?.unread ?? false;
  const parts = [signedIn && presence ? `Palaver – ${t(`status.${presence}`)}` : "Palaver"];
  if (unread) parts.push(t("tray.unread"));
  if (call) parts.push(call.channel);
  return {
    tooltip: parts.join(" · "),
    badge,
    unread,
    status: signedIn?.status ?? null,
    statuses: statuses.map((id) => ({ id, label: t(`status.${id}`) })),
    call,
    labels: {
      show: t("tray.show"),
      status: t("profile.status"),
      mute: t("voice.muted"),
      deafen: t("voice.deafened"),
      leave: t("voice.leave"),
      quit: t("tray.quit"),
    },
  };
}
