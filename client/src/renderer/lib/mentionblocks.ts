// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

// Mentions in a textarea as atomic blocks (caret, selection, delete).

import type { Action } from "svelte/action";

import type { MentionRange } from "./markup";

/** Current mention ranges of the textarea's value. */
export type RangesOf = (value: string) => MentionRange[];

/** Replaces a range and fires input. */
function replace(el: HTMLTextAreaElement, start: number, end: number, text: string): void {
  el.setRangeText(text, start, end, "end");
  el.dispatchEvent(new Event("input", { bubbles: true }));
}

export const mentionBlocks: Action<HTMLTextAreaElement, RangesOf> = (el, rangesOf) => {
  let ranges = rangesOf;
  let snapping = false;
  /** Previous caret position. */
  let last = el.selectionStart;

  const inside = (pos: number): MentionRange | undefined =>
    ranges(el.value).find((r) => pos > r.start && pos < r.end);

  /** Keeps the caret and selection edges out of mentions. */
  function snap(): void {
    if (snapping || document.activeElement !== el) return;
    const { selectionStart: a, selectionEnd: b, selectionDirection: dir } = el;
    let start = a;
    let end = b;
    if (a === b) {
      const r = inside(a);
      if (!r) {
        last = a;
        return;
      }
      // Snap by direction; click: nearer end.
      if (last >= r.end) start = r.start;
      else if (last <= r.start) start = r.end;
      else start = a - r.start < r.end - a ? r.start : r.end;
      end = start;
    } else {
      const ra = inside(a);
      const rb = inside(b);
      if (!ra && !rb) return;
      if (ra) start = ra.start;
      if (rb) end = rb.end;
    }
    snapping = true;
    el.setSelectionRange(start, end, dir);
    snapping = false;
    last = el.selectionStart;
  }

  function onBeforeInput(e: InputEvent): void {
    const a = el.selectionStart;
    const b = el.selectionEnd;
    const all = ranges(el.value);
    if (e.inputType === "deleteContentBackward" && a === b) {
      const r = all.find((x) => a > x.start && a <= x.end);
      if (r) {
        e.preventDefault();
        replace(el, r.start, r.end, "");
      }
    } else if (e.inputType === "deleteContentForward" && a === b) {
      const r = all.find((x) => a >= x.start && a < x.end);
      if (r) {
        e.preventDefault();
        replace(el, r.start, r.end, "");
      }
    }
  }

  document.addEventListener("selectionchange", snap);
  el.addEventListener("beforeinput", onBeforeInput);
  return {
    update(next) {
      ranges = next;
    },
    destroy() {
      document.removeEventListener("selectionchange", snap);
      el.removeEventListener("beforeinput", onBeforeInput);
    },
  };
};

/** Draft pieces for the highlight mirror. */
export function pieces(text: string, ranges: MentionRange[]): { text: string; mention: boolean }[] {
  const out: { text: string; mention: boolean }[] = [];
  let i = 0;
  for (const r of ranges) {
    if (r.start > i) out.push({ text: text.slice(i, r.start), mention: false });
    out.push({ text: text.slice(r.start, r.end), mention: true });
    i = r.end;
  }
  // Trailing newline: pad for the mirror.
  out.push({ text: `${text.slice(i)}\u200b`, mention: false });
  return out;
}
