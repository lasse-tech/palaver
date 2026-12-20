// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Xbox controller (Bridge.onGamepad, docs/architecture.md, "Xbox client"). Directions go to the focused element as
// synthetic arrow keys first, so the widgets with their own keyboard model stay in charge; when nothing takes the key,
// focus moves to the nearest focusable element in that direction. A synthetic key has no default action, so "accept"
// clicks instead of sending Enter.

import type { GamepadAction } from "../../shared/bridge";

type Direction = "up" | "down" | "left" | "right";

const arrowKeys: Record<Direction, string> = { up: "ArrowUp", down: "ArrowDown", left: "ArrowLeft", right: "ArrowRight" };

const focusable = [
  "a[href]",
  "button:not([disabled])",
  "input:not([disabled]):not([type=hidden])",
  "select:not([disabled])",
  "textarea:not([disabled])",
  "[contenteditable=true]",
  "[tabindex]:not([tabindex='-1'])",
].join(",");

/** The open dialog focus stays in, else the document. */
/** Where focus stays: the fullscreen element (a stream tile), else the open dialog, else the document. */
function scope(): ParentNode {
  if (document.fullscreenElement) return document.fullscreenElement;
  const dialogs = document.querySelectorAll<HTMLElement>("[aria-modal=true]");
  return dialogs[dialogs.length - 1] ?? document;
}

function visible(el: HTMLElement): boolean {
  if (el.closest("[inert], [aria-hidden=true]")) return false;
  const rect = el.getBoundingClientRect();
  return rect.width > 0 && rect.height > 0 && getComputedStyle(el).visibility !== "hidden";
}

function candidates(): HTMLElement[] {
  return [...scope().querySelectorAll<HTMLElement>(focusable)].filter(visible);
}

/**
 * Nearest candidate in the direction: the distance along it plus twice the offset across it, so a target in line
 * beats a closer one off to the side. Only elements that lie beyond the current one's edge count.
 */
function nearest(from: DOMRect, direction: Direction, elements: HTMLElement[]): HTMLElement | null {
  const cx = from.left + from.width / 2;
  const cy = from.top + from.height / 2;
  let best: HTMLElement | null = null;
  let bestScore = Infinity;
  for (const el of elements) {
    const r = el.getBoundingClientRect();
    const x = r.left + r.width / 2;
    const y = r.top + r.height / 2;
    let along: number;
    let across: number;
    switch (direction) {
      case "up":
        if (r.bottom > from.top + 1) continue;
        along = from.top - r.bottom;
        across = Math.abs(x - cx);
        break;
      case "down":
        if (r.top < from.bottom - 1) continue;
        along = r.top - from.bottom;
        across = Math.abs(x - cx);
        break;
      case "left":
        if (r.right > from.left + 1) continue;
        along = from.left - r.right;
        across = Math.abs(y - cy);
        break;
      case "right":
        if (r.left < from.right - 1) continue;
        along = r.left - from.right;
        across = Math.abs(y - cy);
        break;
    }
    const score = along + 2 * across;
    if (score < bestScore) {
      bestScore = score;
      best = el;
    }
  }
  return best;
}

function focus(el: HTMLElement): void {
  el.focus();
  el.scrollIntoView({ block: "nearest", inline: "nearest" });
}

/** The focused element, or null when focus sits on the page itself. */
function active(): HTMLElement | null {
  const el = document.activeElement;
  return el instanceof HTMLElement && el !== document.body ? el : null;
}

/** Sends a key to the focused element; true if a widget took it (cancelled it or moved focus). */
function sendKey(target: Element, key: string): boolean {
  const before = document.activeElement;
  const event = new KeyboardEvent("keydown", { key, code: key, bubbles: true, cancelable: true });
  const notCancelled = target.dispatchEvent(event);
  target.dispatchEvent(new KeyboardEvent("keyup", { key, code: key, bubbles: true, cancelable: true }));
  return !notCancelled || document.activeElement !== before;
}

/** Widgets that move focus among their items with arrow keys (roving tabindex). */
const composites = "[role=radiogroup],[role=tablist],[role=toolbar],[role=menu],[role=menubar],[role=listbox],[role=tree],[role=grid]";

const items = "button:not([disabled]),[role=radio],[role=tab],[role=menuitem],[role=menuitemradio],[role=menuitemcheckbox],[role=option],[role=treeitem],[role=gridcell]";

function move(direction: Direction): void {
  const current = active();
  if (!current) {
    const first = candidates()[0];
    if (first) focus(first);
    return;
  }
  const from = current.getBoundingClientRect();
  const composite = current.closest<HTMLElement>(composites);
  const inside = composite
    ? [...composite.querySelectorAll<HTMLElement>(items)].filter((el) => el !== current && !el.matches(":disabled") && visible(el))
    : [];
  if (composite && selectsOnArrow(composite)) {
    // Radio groups and tabs select with the arrow key (Segmented: Split, Video, Editor); passing through with the
    // stick must not switch the view, so focus moves over their options like over any element, and A selects.
    const target = nearest(from, direction, [...inside, ...candidates().filter((el) => !composite.contains(el))]);
    if (target) focus(target);
    return;
  }
  if (composite) {
    // Such widgets take every arrow and wrap around at the ends: give them the key only while they have an item
    // that way, otherwise leave them – a vertical move out of a horizontal group, too.
    // A role alone is no keyboard model (CallBar is a toolbar without one): when the widget does not take the key,
    // its items are ordinary targets.
    if (nearest(from, direction, inside) && sendKey(current, arrowKeys[direction])) return;
  } else if (!editable(current) && sendKey(current, arrowKeys[direction])) {
    return;
  }
  const outside = candidates().filter((el) => el !== current && !composite?.contains(el));
  const target = nearest(from, direction, [...inside, ...outside]);
  if (target) focus(target);
}

/**
 * Text fields and editors (the minutes' CodeMirror) take arrow keys for the caret and never let focus go; with the
 * controller they are left like any element. Text and caret come from the on-screen or a USB keyboard.
 */
function editable(el: HTMLElement): boolean {
  if (el.isContentEditable || el instanceof HTMLTextAreaElement) return true;
  return el instanceof HTMLInputElement && !["checkbox", "radio", "range", "button", "submit", "reset", "file", "color"].includes(el.type);
}

function selectsOnArrow(composite: HTMLElement): boolean {
  const role = composite.getAttribute("role");
  return role === "radiogroup" || role === "tablist";
}

/**
 * A: click the focused element. A select opens its list with showPicker(), as click() from script does not; the A
 * press is a trusted keydown, which gives the user activation it needs.
 */
function accept(): void {
  const el = active();
  if (el instanceof HTMLSelectElement || isRange(el)) engage(el);
  else el?.click();
}

function isRange(el: Element | null): el is HTMLInputElement {
  return el instanceof HTMLInputElement && el.type === "range";
}

/**
 * Focus engagement, as Microsoft's gamepad guidance has it ("Gamepad and remote control interactions"): A engages a
 * select or slider, B disengages it. Engaged, a select takes up and down, a slider left and right; otherwise the
 * stick moves on, so neither traps focus (UWP's Slider requires engagement by default for that reason). The native
 * select list is no use here: a popup of its own that takes no gamepad keys, not even B.
 */
let engaged: HTMLSelectElement | HTMLInputElement | null = null;

function engage(el: HTMLSelectElement | HTMLInputElement): void {
  if (engaged === el) {
    disengage();
    return;
  }
  disengage();
  engaged = el;
  el.dataset.engaged = "";
  el.addEventListener("blur", disengage, { once: true });
}

function disengage(): void {
  if (!engaged) return;
  delete engaged.dataset.engaged;
  engaged.removeEventListener("blur", disengage);
  engaged = null;
}

/** Engaged control: the select to the next option that can be chosen, the slider by one step. */
function adjust(el: HTMLSelectElement | HTMLInputElement, direction: Direction): void {
  const vertical = direction === "up" || direction === "down";
  const by = direction === "down" || direction === "right" ? 1 : -1;
  if (el instanceof HTMLSelectElement) {
    if (!vertical) return;
    const options = [...el.options];
    let i = el.selectedIndex + by;
    while (i >= 0 && i < options.length && options[i]?.disabled) i += by;
    if (i < 0 || i >= options.length) return;
    el.selectedIndex = i;
  } else {
    if (vertical) return;
    // A synthetic key has no default action, so the step is taken here (components/ui/Range).
    if (by > 0) el.stepUp();
    else el.stepDown();
  }
  el.dispatchEvent(new Event("input", { bubbles: true }));
  el.dispatchEvent(new Event("change", { bubbles: true }));
}

/** B: the back handlers (lib/back.ts) first, as Android's back gesture; otherwise Escape. */
function back(): void {
  if (engaged) {
    disengage();
    return;
  }
  const event = new Event("palaver-back", { cancelable: true });
  window.dispatchEvent(event);
  if (event.defaultPrevented) return;
  sendKey(active() ?? document.body, "Escape");
}

/** Menu: the context menu of the focused element, as a long press or right click would open it. */
function menu(): void {
  const el = active();
  if (!el) return;
  const r = el.getBoundingClientRect();
  el.dispatchEvent(
    new MouseEvent("contextmenu", {
      bubbles: true,
      cancelable: true,
      clientX: r.left + r.width / 2,
      clientY: r.top + r.height / 2,
    }),
  );
}

/** Bumpers: page through the nearest scrollable area around focus. */
function page(sign: 1 | -1): void {
  for (let el = active(); el; el = el.parentElement) {
    const { overflowY } = getComputedStyle(el);
    if ((overflowY === "auto" || overflowY === "scroll") && el.scrollHeight > el.clientHeight) {
      el.scrollBy({ top: sign * el.clientHeight * 0.8, behavior: "smooth" });
      return;
    }
  }
}

function onAction(action: GamepadAction): void {
  switch (action) {
    case "up":
    case "down":
    case "left":
    case "right":
      if (engaged) adjust(engaged, action);
      else move(action);
      return;
    case "accept":
      accept();
      return;
    case "back":
      back();
      return;
    case "menu":
      menu();
      return;
    case "pageUp":
      page(-1);
      return;
    case "pageDown":
      page(1);
      return;
    case "stage":
      stage();
      return;
    case "nav":
      nav();
      return;
  }
}

/** X: the play button of the first stream tile, or its controls; again: the next tile. */
function stage(): void {
  if (scope() !== document) return;
  const tiles = [...document.querySelectorAll<HTMLElement>(".pv-tile--screen")].filter(visible);
  if (tiles.length === 0) return;
  const at = tiles.findIndex((tile) => tile.contains(document.activeElement));
  const tile = tiles[(at + 1) % tiles.length];
  if (!tile) return;
  const target = tile.querySelector<HTMLElement>(".play") ?? [...tile.querySelectorAll<HTMLElement>(focusable)].find(visible);
  if (target) focus(target);
}

/** View: the open channel in the channel list, else the first channel. */
function nav(): void {
  if (scope() !== document) return;
  const channels = [...document.querySelectorAll<HTMLElement>(".pv-channel")].filter(visible);
  const target = channels.find((el) => el.getAttribute("aria-current") === "page") ?? channels[0];
  if (target) focus(target);
}

/** Starts controller input; does nothing without Bridge.onGamepad. */
export function startGamepad(): void {
  window.palaver.onGamepad?.(onAction);
}
