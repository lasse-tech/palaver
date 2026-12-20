// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Sheet, dialog and list motion on phones (#55).

import { cubicIn, cubicOut } from "svelte/easing";
import { slide, type TransitionConfig } from "svelte/transition";
import { MediaQuery } from "svelte/reactivity";

const reduce = new MediaQuery("prefers-reduced-motion: reduce");

/** prefers-reduced-motion is set. */
export function motionReduced(): boolean {
  return reduce.current;
}

/** Dialogs as bottom sheets: narrow and touch-only (same rule in app.css). */
export const sheetLayout = new MediaQuery("(width < 700px) and (hover: none) and (pointer: coarse)");

/** Durations, ms. */
const inMs = 240;
const outMs = 180;

/** Scrim fade. */
export function scrim(_node: Element, { out = false }: { out?: boolean } = {}): TransitionConfig {
  if (reduce.current || !sheetLayout.current) return { duration: 0 };
  return { duration: out ? outMs : inMs, easing: out ? cubicIn : cubicOut, css: (t) => `opacity: ${String(t)}` };
}

/** Sheet slide from the bottom edge. */
export function rise(node: Element, { out = false }: { out?: boolean } = {}): TransitionConfig {
  if (reduce.current || !sheetLayout.current) return { duration: 0 };
  const height = (node as HTMLElement).offsetHeight || 400;
  return {
    duration: out ? outMs : inMs,
    easing: out ? cubicIn : cubicOut,
    css: (t) => `transform: translateY(${String((1 - t) * height)}px)`,
  };
}

/** Phone motion is on: narrow, touch, motion not reduced. */
function phoneMotion(): boolean {
  return !reduce.current && sheetLayout.current;
}

/** List rows coming and going (folding a channel group, a channel added or removed): they open and close. */
export function fold(node: Element, { out = false }: { out?: boolean } = {}): TransitionConfig {
  if (!phoneMotion()) return { duration: 0 };
  // The row-by-row entry (app.css, pv-list-in) is for a pane being shown; here the row would wait in an empty gap.
  if (!out) for (const a of node.getAnimations({ subtree: true })) a.finish();
  return slide(node, { duration: out ? outMs : inMs, easing: out ? cubicIn : cubicOut });
}

/** Content loaded into a shown pane (a channel's messages): fades in, rising slightly, instead of popping up. */
export function appear(node: HTMLElement): void {
  if (!phoneMotion()) return;
  node.animate([{ opacity: 0, transform: "translateY(8px)" }, { opacity: 1, transform: "none" }], {
    duration: inMs,
    easing: "cubic-bezier(0.2, 0, 0, 1)",
  });
}
