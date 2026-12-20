// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Android back gesture: cancelable "palaver-back" event on window; the latest handler returning true cancels it.

type Handler = () => boolean;

const handlers: Handler[] = [];

window.addEventListener("palaver-back", (e) => {
  for (let i = handlers.length - 1; i >= 0; i--) {
    if (handlers[i]?.()) {
      e.preventDefault();
      return;
    }
  }
});

/** Registers a back handler; returns the function that removes it. */
export function onBack(handler: Handler): () => void {
  handlers.push(handler);
  return () => {
    const i = handlers.lastIndexOf(handler);
    if (i >= 0) handlers.splice(i, 1);
  };
}
