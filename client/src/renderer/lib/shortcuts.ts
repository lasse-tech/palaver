// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// App shortcuts: primary modifier (Cmd on macOS, else Ctrl) + Shift + letter.

import { t } from "./i18n.svelte";

// Browser: the reported OS.
const isMac = (window.palaver.os ?? window.palaver.platform) === "darwin";

export type Letter = "M" | "D" | "L";

/** Whether a key event is primary modifier + Shift + letter. */
export function matches(e: KeyboardEvent, letter: Letter): boolean {
  const primary = isMac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey;
  return primary && e.shiftKey && !e.altKey && e.code === `Key${letter}`;
}

/** As shown to the user: "⇧⌘M" on macOS, "Strg+Umschalt+M" / "Ctrl+Shift+M" elsewhere. */
export function label(letter: Letter): string {
  return isMac ? `⇧⌘${letter}` : `${t("keys.ctrl")}+${t("keys.shift")}+${letter}`;
}

/** For aria-keyshortcuts. */
export function aria(letter: Letter): string {
  return `${isMac ? "Meta" : "Control"}+Shift+${letter}`;
}

/** A CodeMirror key ("Mod-Shift-8", "Mod-b") as shown to the user: "⌘⇧8" on macOS, "Strg+Umschalt+8" elsewhere. */
export function comboLabel(combo: string): string {
  const parts = combo.split("-").map((k) => (k.length === 1 ? k.toUpperCase() : k));
  if (isMac) return parts.map((k) => ({ Mod: "⌘", Shift: "⇧", Alt: "⌥" })[k] ?? k).join("");
  return parts.map((k) => (k === "Mod" ? t("keys.ctrl") : k === "Shift" ? t("keys.shift") : k)).join("+");
}

/** The same for aria-keyshortcuts ("Control+Shift+8", "Meta+B"). */
export function comboAria(combo: string): string {
  return combo
    .split("-")
    .map((k) => (k === "Mod" ? (isMac ? "Meta" : "Control") : k.length === 1 ? k.toUpperCase() : k))
    .join("+");
}
