// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Moves an element to <body>: shown even inside a hidden server view.

import type { Action } from "svelte/action";

export const portal: Action = (el) => {
  document.body.append(el);
  return {
    destroy() {
      el.remove();
    },
  };
};
