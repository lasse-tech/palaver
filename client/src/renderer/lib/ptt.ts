// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Push-to-talk key: capture and display name.

import type { PttBinding } from "../../shared/bridge";
import { t } from "./i18n.svelte";

/** Keys excluded from push-to-talk (Escape, Tab). */
const refused = new Set(["Escape", "Tab"]);

/** Binding for a key or mouse event; null if not bindable. */
export function bindingOf(e: KeyboardEvent | MouseEvent): PttBinding | null {
  if (e instanceof KeyboardEvent) return e.code && !refused.has(e.code) ? { kind: "key", code: e.code } : null;
  // MouseEvent.button 3 and 4 are the side buttons (back, forward).
  if (e.button === 3) return { kind: "mouse", button: 4 };
  if (e.button === 4) return { kind: "mouse", button: 5 };
  return null;
}

/** Display name of a key, e.g. "F8", "Strg links", "Maustaste 4". */
export function bindingLabel(b: PttBinding): string {
  if (b.kind === "mouse") return t("ptt.mouse", { n: b.button });
  const code = b.code;
  const side = code.endsWith("Left") ? ` ${t("ptt.left")}` : code.endsWith("Right") ? ` ${t("ptt.right")}` : "";
  if (code.startsWith("Control")) return t("keys.ctrl") + side;
  if (code.startsWith("Shift")) return t("keys.shift") + side;
  if (code.startsWith("Alt")) return `Alt${side}`;
  if (code.startsWith("Meta")) return t("ptt.meta") + side;
  if (code === "Space") return t("ptt.space");
  if (code === "CapsLock") return t("ptt.capsLock");
  const letter = /^Key([A-Z])$/.exec(code) ?? /^Digit(\d)$/.exec(code);
  if (letter?.[1]) return letter[1];
  return code.replace(/^Numpad/, "Num ");
}
