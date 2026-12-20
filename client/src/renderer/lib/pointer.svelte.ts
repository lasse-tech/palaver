// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Touch-only detection (#18): hover none and pointer coarse.

const query = window.matchMedia("(hover: none) and (pointer: coarse)");

class Pointer {
  touch = $state(query.matches);

  constructor() {
    query.addEventListener("change", (e) => {
      this.touch = e.matches;
    });
  }
}

export const pointer = new Pointer();
