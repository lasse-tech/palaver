// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// The landing channel is the one plain-text channel (docs/e2ee.md). The server marks it, so this device pins the
// first one it sees per server: the landing channel can neither be deleted nor moved, so another channel that claims
// it later is a server turning a private channel into a plain one. It stays encrypted here.

function pinKey(server: string): string {
  return `palaver.landing.${server}`;
}

function pinned(server: string): number | null {
  try {
    const v = Number(localStorage.getItem(pinKey(server)));
    return Number.isSafeInteger(v) && v > 0 ? v : null;
  } catch {
    return null;
  }
}

/** Whether the channel is the server's landing channel as first seen on this device; pins it on first sight. */
export function trustedLanding(server: string, channel: { id: number; landing: boolean }): boolean {
  if (!channel.landing) return false;
  // Command-line tools (bot, seeder) keep no pins.
  if (typeof localStorage === "undefined") return true;
  const known = pinned(server);
  if (known === null) {
    try {
      localStorage.setItem(pinKey(server), String(channel.id));
    } catch (err) {
      console.warn("pin landing channel", err);
    }
    return true;
  }
  if (known !== channel.id) console.warn("server marks another channel as landing channel", channel.id, known);
  return known === channel.id;
}
