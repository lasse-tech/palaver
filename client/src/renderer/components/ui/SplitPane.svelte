<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  import { t } from "../../lib/i18n.svelte";

  interface Props {
    /** Share of the height above the splitter, 0–1. */
    value: number;
    /** Default share (Enter, double click). */
    initial: number;
    /** Visible parts. */
    show: "both" | "top" | "bottom";
    topLabel: string;
    bottomLabel: string;
    /** Minimum part heights, CSS px. */
    minTop?: number;
    minBottom?: number;
    /** While dragging. */
    onChange: (value: number) => void;
    /** Final share after drag or key press. */
    onCommit: (value: number) => void;
    top: Snippet;
    bottom: Snippet;
  }

  let {
    value,
    initial,
    show,
    topLabel,
    bottomLabel,
    minTop = 160,
    minBottom = 180,
    onChange,
    onCommit,
    top,
    bottom,
  }: Props = $props();

  const id = `split-${Math.random().toString(36).slice(2)}`;
  let box = $state<HTMLElement>();
  let splitter = $state<HTMLElement>();
  let dragging = $state(false);

  /** Share bounds from the minimum heights. */
  function clamp(v: number): number {
    const height = (box?.getBoundingClientRect().height ?? 700) - (splitter?.offsetHeight ?? 16);
    const lo = Math.min(0.5, minTop / height);
    const hi = Math.max(0.5, 1 - minBottom / height);
    return Math.min(hi, Math.max(lo, v));
  }

  function fromY(y: number): number {
    if (!box) return value;
    const r = box.getBoundingClientRect();
    const s = splitter?.offsetHeight ?? 16;
    return (y - r.top - s / 2) / (r.height - s);
  }

  function down(e: PointerEvent): void {
    if (e.button > 0) return;
    e.preventDefault();
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    (e.currentTarget as HTMLElement).focus({ preventScroll: true });
    dragging = true;
  }

  function move(e: PointerEvent): void {
    if (dragging) onChange(clamp(fromY(e.clientY)));
  }

  function up(): void {
    if (!dragging) return;
    dragging = false;
    onCommit(value);
  }

  function set(v: number): void {
    const next = clamp(v);
    onChange(next);
    onCommit(next);
  }

  function key(e: KeyboardEvent): void {
    const steps: Record<string, number> = { ArrowUp: -0.05, ArrowDown: 0.05, PageUp: -0.2, PageDown: 0.2 };
    const step = steps[e.key];
    let next: number | null = null;
    if (step !== undefined) next = value + step;
    else if (e.key === "Home") next = 0;
    else if (e.key === "End") next = 1;
    else if (e.key === "Enter") next = initial;
    if (next === null) return;
    e.preventDefault();
    set(next);
  }

  const now = $derived(Math.round(value * 100));
</script>

<div class={["pv-split", `pv-split--${show}`]} bind:this={box}>
  {#if show !== "bottom"}
    <div
      class="pv-split__top"
      id="{id}-top"
      style:height={show === "both" ? `calc((100% - var(--pv-splitter-h)) * ${String(value)})` : undefined}
    >
      {@render top()}
    </div>
  {/if}
  {#if show === "both"}
    <!-- Splitter as slider: ↑/↓ 5 %, Page ↑/↓ 20 %, Home/End, Enter/double click: default. -->
    <div
      bind:this={splitter}
      class={["pv-splitter", dragging && "pv-splitter--dragging"]}
      role="slider"
      tabindex="0"
      aria-orientation="vertical"
      aria-controls="{id}-top"
      aria-label="{topLabel} / {bottomLabel}"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={now}
      aria-valuetext={t("split.value", { top: topLabel, topShare: now, bottom: bottomLabel, bottomShare: 100 - now })}
      onpointerdown={down}
      onpointermove={move}
      onpointerup={up}
      onpointercancel={up}
      onkeydown={key}
      ondblclick={() => {
        set(initial);
      }}
    >
      <span class="pv-splitter__grip" aria-hidden="true"></span>
    </div>
  {/if}
  {#if show !== "top"}
    <div class="pv-split__bottom">{@render bottom()}</div>
  {/if}
</div>
