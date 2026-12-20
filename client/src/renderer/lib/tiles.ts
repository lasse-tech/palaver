// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

/** Tile width over height (design system: 16:10). */
const ratio = 16 / 10;
/** Narrower tiles are unreadable: the scrolling grid takes over. */
const minWidth = 140;

/** The widest tile with which n tiles fit into width × height; null: they don't. */
export function fitTiles(n: number, width: number, height: number, gap: number): number | null {
  let best = 0;
  for (let columns = 1; columns <= n; columns++) {
    const rows = Math.ceil(n / columns);
    const byWidth = (width - gap * (columns - 1)) / columns;
    const byHeight = ((height - gap * (rows - 1)) / rows) * ratio;
    best = Math.max(best, Math.min(byWidth, byHeight));
  }
  return best < minWidth ? null : Math.floor(best);
}
