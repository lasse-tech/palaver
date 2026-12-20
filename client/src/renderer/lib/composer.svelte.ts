// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Text inserted into the open channel's composer from elsewhere.

export const composer = $state<{ insert: { text: string; n: number } | null }>({ insert: null });

let count = 0;

/** Appends text to the draft of the open text channel and focuses it. */
export function insertIntoComposer(text: string): void {
  count += 1;
  composer.insert = { text, n: count };
}
