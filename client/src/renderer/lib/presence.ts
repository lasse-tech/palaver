// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// The user's own status as reported to the server.

import type { StatusSetting } from "../../shared/bridge";
import type { Presence } from "./api";

/** Report interval (server: offline after 75 s). */
export const heartbeatMs = 30_000;

/** Input-free time until automatic idle. */
export const idleAfterSeconds = 10 * 60;

/** The status to report for a setting and the system's idle time. */
export async function currentStatus(setting: StatusSetting): Promise<Presence> {
  if (setting !== "auto") return setting;
  return (await window.palaver.idleSeconds()) >= idleAfterSeconds ? "idle" : "online";
}
