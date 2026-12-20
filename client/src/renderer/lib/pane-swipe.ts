// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Phones: swiping between the panes. Right shows the pane to the left (channels from the channel, the channel from the
// members), left the one to the right. The shown pane follows the finger, the next one comes in from underneath; on
// release it settles either way. The screen edges belong to the system's back gesture, so a swipe starts anywhere
// else. Not inside fields, dialogs or anything that scrolls sideways itself.

import { tick } from "svelte";
import type { Action } from "svelte/action";

import { motionReduced } from "./motion";
import type { Pane, Panes } from "./panes.svelte";

/** Left to right as on screen; each pane's element in the layout. */
const order: { pane: Pane; selector: string }[] = [
  { pane: "nav", selector: ":scope > .sidebar" },
  { pane: "content", selector: ":scope > main" },
  { pane: "members", selector: ":scope > .members" },
];

/** Android's edge band for the back gesture, CSS px. */
const edge = 24;
/** Movement before the swipe picks a direction, px. */
const slop = 10;
/** Share of the width, or speed in px/ms, past which a release switches. */
const commitShare = 0.35;
const commitSpeed = 0.4;
/** How far the pane underneath starts, as a share of the width. */
const parallax = 0.25;
const settleMs = 220;
const easing = "cubic-bezier(0.2, 0, 0, 1)";

/** Starts in a field, a dialog or something that scrolls sideways: the touch is not a swipe. */
function blocked(target: Element, pane: HTMLElement): boolean {
  if (target.closest("input, textarea, select, [contenteditable], dialog, [role='dialog']")) return true;
  for (let el: Element | null = target; el && el !== pane; el = el.parentElement) {
    const overflow = getComputedStyle(el).overflowX;
    if ((overflow === "auto" || overflow === "scroll") && el.scrollWidth > el.clientWidth) return true;
  }
  return false;
}

interface Drag {
  /** The shown pane, and the one coming in. */
  pane: Pane;
  from: HTMLElement;
  to: HTMLElement;
  next: Pane;
  /** +1: the finger moves right, the pane to the left comes in. */
  sign: 1 | -1;
}

export const paneSwipe: Action<HTMLElement, Panes> = (layout, initial) => {
  let panes = initial;
  let start: { x: number; y: number; target: Element } | null = null;
  let drag: Drag | null = null;
  /** A release is still settling: no new swipe until it has. */
  let settling = false;
  let last = { x: 0, t: 0 };
  let speed = 0;

  const width = (): number => layout.clientWidth || 1;

  function place(dx: number): void {
    if (!drag) return;
    const w = width();
    const d = drag.sign > 0 ? Math.min(Math.max(dx, 0), w) : Math.max(Math.min(dx, 0), -w);
    const progress = Math.abs(d) / w;
    drag.from.style.transform = `translateX(${String(d)}px)`;
    drag.to.style.transform = `translateX(${String(-drag.sign * w * parallax * (1 - progress))}px)`;
  }

  function begin(dx: number): boolean {
    const i = order.findIndex((o) => o.pane === panes.pane);
    const sign = dx > 0 ? 1 : -1;
    const near = order[i - sign];
    const fromSel = order[i]?.selector;
    if (!near || !fromSel || !start) return false;
    const from = layout.querySelector<HTMLElement>(fromSel);
    const to = layout.querySelector<HTMLElement>(near.selector);
    if (!from || !to || blocked(start.target, from)) return false;
    drag = { pane: panes.pane, from, to, next: near.pane, sign };
    panes.swipe = near.pane;
    from.style.zIndex = "1";
    return true;
  }

  function clear(d: Drag): void {
    for (const el of [d.from, d.to]) {
      for (const a of el.getAnimations()) a.cancel();
      el.style.transform = "";
      el.style.zIndex = "";
    }
  }

  /** Ends the drag; cancelled (touchcancel): always back to the old pane. */
  function settle(d: Drag, dx: number, cancelled: boolean): void {
    const w = width();
    const commit = !cancelled && (Math.abs(dx) > w * commitShare || speed * d.sign > commitSpeed);
    const fromEnd = commit ? `translateX(${String(d.sign * w)}px)` : "translateX(0)";
    const toEnd = commit ? "translateX(0)" : `translateX(${String(-d.sign * w * parallax)}px)`;
    // Switched at once (the top bar follows the release); the old pane stays shown until it has moved out.
    if (commit) {
      panes.pane = d.next;
      panes.swipe = d.pane;
    }
    settling = true;
    const done = async (): Promise<void> => {
      panes.swipe = null;
      await tick();
      clear(d);
      settling = false;
    };
    if (motionReduced()) {
      void done();
      return;
    }
    const options: KeyframeAnimationOptions = { duration: settleMs, easing, fill: "forwards" };
    d.to.animate([{ transform: d.to.style.transform }, { transform: toEnd }], options);
    d.from
      .animate([{ transform: d.from.style.transform }, { transform: fromEnd }], options)
      .finished.then(done, done);
  }

  function onStart(e: TouchEvent): void {
    start = null;
    const touch = e.touches[0];
    if (!panes.phone.current || drag || settling || e.touches.length !== 1 || !touch) return;
    if (touch.clientX < edge || touch.clientX > window.innerWidth - edge) return;
    if (!(e.target instanceof Element)) return;
    start = { x: touch.clientX, y: touch.clientY, target: e.target };
    last = { x: touch.clientX, t: e.timeStamp };
    speed = 0;
  }

  function onMove(e: TouchEvent): void {
    const touch = e.touches[0];
    if (!start || !touch) return;
    const dx = touch.clientX - start.x;
    if (!drag) {
      const dy = touch.clientY - start.y;
      if (Math.max(Math.abs(dx), Math.abs(dy)) < slop) return;
      // Mostly vertical: a scroll, not a swipe.
      if (Math.abs(dx) < Math.abs(dy) * 1.2 || !begin(dx)) {
        start = null;
        return;
      }
    }
    if (e.cancelable) e.preventDefault();
    const dt = e.timeStamp - last.t;
    if (dt > 0) speed = (touch.clientX - last.x) / dt;
    last = { x: touch.clientX, t: e.timeStamp };
    place(dx);
  }

  function onEnd(e: TouchEvent): void {
    const d = drag;
    const s = start;
    drag = null;
    start = null;
    if (!d || !s) return;
    const touch = e.changedTouches[0];
    const cancelled = e.type === "touchcancel" || !touch;
    settle(d, cancelled ? 0 : touch.clientX - s.x, cancelled);
  }

  layout.addEventListener("touchstart", onStart, { passive: true });
  layout.addEventListener("touchmove", onMove, { passive: false });
  layout.addEventListener("touchend", onEnd);
  layout.addEventListener("touchcancel", onEnd);
  return {
    update(next) {
      panes = next;
    },
    destroy() {
      layout.removeEventListener("touchstart", onStart);
      layout.removeEventListener("touchmove", onMove);
      layout.removeEventListener("touchend", onEnd);
      layout.removeEventListener("touchcancel", onEnd);
    },
  };
};
