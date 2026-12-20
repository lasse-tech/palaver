// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Link previews the user hid, per server and message, kept on this device only (the server never learns it).

import { SvelteSet } from "svelte/reactivity";

const storeKey = "palaver.hidden-previews";
/** Oldest entries drop out beyond this. */
const maxEntries = 500;

function key(server: string, messageId: number): string {
  return `${server}#${String(messageId)}`;
}

function load(): string[] {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(storeKey) ?? "[]");
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return [];
  }
}

const hidden = new SvelteSet<string>(load());

function save(): void {
  try {
    localStorage.setItem(storeKey, JSON.stringify([...hidden].slice(-maxEntries)));
  } catch {
    // Without storage: hidden until restart.
  }
}

/** Whether the preview of this message is hidden. */
export function previewHidden(server: string, messageId: number): boolean {
  return hidden.has(key(server, messageId));
}

/** Hides or shows the preview of this message. */
export function hidePreview(server: string, messageId: number, hide: boolean): void {
  if (hide) hidden.add(key(server, messageId));
  else hidden.delete(key(server, messageId));
  save();
}
