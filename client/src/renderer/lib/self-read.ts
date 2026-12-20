// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Read marker of the direct message to oneself, kept per device: the account's marker moves as soon as the sending
// device shows the message, so the other devices would never see it unread.

const storeKey = "palaver.self-read";

type Markers = Record<string, Record<string, number>>;

function readAll(): Markers {
  try {
    return JSON.parse(localStorage.getItem(storeKey) ?? "{}") as Markers;
  } catch {
    return {};
  }
}

function writeAll(markers: Markers): void {
  try {
    localStorage.setItem(storeKey, JSON.stringify(markers));
  } catch {
    // Without storage: nothing shows unread after a restart.
  }
}

/** This device's read marker of the channel; null: never seen here. */
export function selfReadOf(server: string, channel: number): number | null {
  return readAll()[server]?.[String(channel)] ?? null;
}

/** Moves this device's read marker forward only. */
export function keepSelfRead(server: string, channel: number, messageId: number): void {
  const markers = readAll();
  const kept = markers[server] ?? {};
  if ((kept[String(channel)] ?? -1) >= messageId) return;
  markers[server] = { ...kept, [String(channel)]: messageId };
  writeAll(markers);
}
