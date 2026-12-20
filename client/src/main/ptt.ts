// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Global push-to-talk: keyboard and mouse hook (uiohook-napi).
// Wayland: GlobalShortcuts portal (portalptt.ts); macOS: needs accessibility permission.

import { systemPreferences } from "electron";
import { uIOhook, UiohookKey, type UiohookKeyboardEvent, type UiohookMouseEvent } from "uiohook-napi";

import type { PttBinding } from "../shared/bridge";
import { bindPortalPtt, stopPortalPtt } from "./portalptt";

/** KeyboardEvent.code → uiohook key name, where the two differ. */
const renamed: Record<string, keyof typeof UiohookKey> = {
  ControlLeft: "Ctrl",
  ControlRight: "CtrlRight",
  AltLeft: "Alt",
  AltRight: "AltRight",
  ShiftLeft: "Shift",
  ShiftRight: "ShiftRight",
  MetaLeft: "Meta",
  MetaRight: "MetaRight",
  NumpadEnter: "NumpadEnter",
};

/** The uiohook keycode of a KeyboardEvent.code, if uiohook knows the key. */
function keycode(code: string): number | undefined {
  const name = renamed[code] ?? code.replace(/^Key([A-Z])$/, "$1").replace(/^Digit(\d)$/, "$1");
  return name in UiohookKey ? UiohookKey[name as keyof typeof UiohookKey] : undefined;
}

let running = false;
let binding: PttBinding | null = null;
let key: number | undefined;
let held = false;
let notify: (down: boolean) => void = () => undefined;

function press(down: boolean): void {
  if (down === held) return; // key repeat
  held = down;
  notify(down);
}

function onKey(down: boolean): (e: UiohookKeyboardEvent) => void {
  return (e) => {
    if (binding?.kind === "key" && e.keycode === key) press(down);
  };
}

function onMouse(down: boolean): (e: UiohookMouseEvent) => void {
  return (e) => {
    if (binding?.kind === "mouse" && e.button === binding.button) press(down);
  };
}

const wayland = process.platform === "linux" && (process.env.XDG_SESSION_TYPE === "wayland" || !!process.env.WAYLAND_DISPLAY);

/** Whether a global hook can work here at all. */
function globalHookPossible(): boolean {
  if (wayland) return false;
  // macOS: prompts for the accessibility permission.
  if (process.platform === "darwin") return systemPreferences.isTrustedAccessibilityClient(true);
  return true;
}

/** Listens for the push-to-talk binding globally (null: stop); false if unsupported. */
export async function setPushToTalk(
  next: PttBinding | null,
  description: string,
  onChange: (down: boolean) => void,
): Promise<boolean> {
  if (wayland) return bindPortalPtt(next?.kind === "key" ? next.code : null, description, onChange);
  notify = onChange;
  if (held) press(false);
  binding = next;
  key = next?.kind === "key" ? keycode(next.code) : undefined;
  if (!next || (next.kind === "key" && key === undefined) || !globalHookPossible()) {
    stopPushToTalk();
    return false;
  }
  if (!running) {
    uIOhook.on("keydown", onKey(true));
    uIOhook.on("keyup", onKey(false));
    uIOhook.on("mousedown", onMouse(true));
    uIOhook.on("mouseup", onMouse(false));
    try {
      uIOhook.start();
    } catch (err) {
      console.warn("push-to-talk hook", err);
      uIOhook.removeAllListeners();
      return false;
    }
    running = true;
  }
  return true;
}

/** Stops the hook (push-to-talk off, or quitting). */
export function stopPushToTalk(): void {
  if (wayland) stopPortalPtt();
  if (!running) return;
  uIOhook.stop();
  uIOhook.removeAllListeners();
  running = false;
  held = false;
}
