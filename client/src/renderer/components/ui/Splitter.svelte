<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  interface Props {
    /** Column width, CSS pixels. */
    value: number;
    min: number;
    max: number;
    /** Default width (double click, Enter). */
    initial: number;
    /** Edge of the positioned parent. */
    at: "right" | "left";
    /** Direction that widens the column. */
    grow: "right" | "left";
    label: string;
    /** While dragging. */
    onChange: (width: number) => void;
    /** Final width after drag or key press. */
    onCommit: (width: number) => void;
  }

  let { value, min, max, initial, at, grow, label, onChange, onCommit }: Props = $props();

  let start: { x: number; width: number } | null = null;
  let dragging = $state(false);

  const clamp = (w: number): number => Math.round(Math.min(max, Math.max(min, w)));

  function down(e: PointerEvent): void {
    if (e.button !== 0) return;
    e.preventDefault();
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    start = { x: e.clientX, width: value };
    dragging = true;
  }

  function move(e: PointerEvent): void {
    if (!start) return;
    const dx = e.clientX - start.x;
    onChange(clamp(start.width + (grow === "right" ? dx : -dx)));
  }

  function up(): void {
    if (!start) return;
    start = null;
    dragging = false;
    onCommit(value);
  }

  function key(e: KeyboardEvent): void {
    const step = e.shiftKey ? 64 : 16;
    const wider = grow === "right" ? "ArrowRight" : "ArrowLeft";
    const narrower = grow === "right" ? "ArrowLeft" : "ArrowRight";
    let next: number | null = null;
    if (e.key === wider) next = value + step;
    else if (e.key === narrower) next = value - step;
    else if (e.key === "Home") next = min;
    else if (e.key === "End") next = max;
    else if (e.key === "Enter") next = initial;
    if (next === null) return;
    e.preventDefault();
    const w = clamp(next);
    onChange(w);
    onCommit(w);
  }
</script>

<!-- Column resize grip: drag, arrows (Shift: bigger), Home/End, Enter/double click: default; a11y slider. -->
<div
  class={["splitter", at, dragging && "dragging"]}
  role="slider"
  aria-orientation="horizontal"
  aria-valuetext="{value} px"
  aria-label={label}
  aria-valuenow={value}
  aria-valuemin={min}
  aria-valuemax={max}
  tabindex="0"
  onpointerdown={down}
  onpointermove={move}
  onpointerup={up}
  onpointercancel={up}
  onkeydown={key}
  ondblclick={() => {
    onChange(initial);
    onCommit(initial);
  }}
></div>

<style>
  .splitter {
    position: absolute;
    top: 0;
    bottom: 0;
    z-index: 4;
    width: 9px;
    cursor: col-resize;
    touch-action: none;
  }

  .splitter.right {
    right: -5px;
  }

  .splitter.left {
    left: -5px;
  }

  /* Thin line on hover, focus, drag. */
  .splitter::after {
    content: "";
    position: absolute;
    top: 0;
    bottom: 0;
    left: 4px;
    width: 1px;
    background: transparent;
    transition: background 120ms ease;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .splitter:hover::after {
      width: 3px;
      left: 3px;
      background: var(--line-strong);
    }
  }

  .splitter.dragging::after,
  .splitter:focus-visible::after {
    width: 3px;
    left: 3px;
    background: var(--focus);
  }

  .splitter:focus-visible {
    outline: none;
  }

  @media (prefers-reduced-motion: reduce) {
    .splitter::after {
      transition: none;
    }
  }
</style>
