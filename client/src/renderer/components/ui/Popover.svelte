<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { onMount, tick, type Snippet } from "svelte";

  import { onBack } from "../../lib/back";
  import { focusable, trapTab } from "../../lib/focus-trap";
  import { sheetLayout } from "../../lib/motion";
  import BottomSheet from "./BottomSheet.svelte";

  // Design-system Popover: non-modal dialog beside its trigger, kept 8 px inside the window; BottomSheet on narrow touch.

  type Side = "left" | "right" | "bottom" | "top";

  interface Props {
    /** Trigger button (aria-haspopup="dialog", aria-expanded). */
    anchor: HTMLElement;
    placement?: Side;
    onClose: () => void;
    /** Id of the naming element; label: sheet label. */
    labelledBy: string;
    label: string;
    children: Snippet;
  }

  let { anchor, placement = "left", onClose, labelledBy, label, children }: Props = $props();

  const gap = 8;
  const margin = 8;
  const orders: Record<Side, Side[]> = {
    left: ["left", "right", "bottom", "top"],
    right: ["right", "left", "bottom", "top"],
    bottom: ["bottom", "top", "right", "left"],
    top: ["top", "bottom", "right", "left"],
  };

  let panel = $state<HTMLDivElement>();
  let pos = $state<{ x: number; y: number } | null>(null);

  function place(): void {
    if (!panel) return;
    const r = anchor.getBoundingClientRect();
    const w = panel.offsetWidth;
    const h = panel.offsetHeight;
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    const at = (side: Side): { x: number; y: number; fits: boolean } => {
      if (side === "left") return { x: r.left - gap - w, y: r.top, fits: r.left - gap - w >= margin };
      if (side === "right") return { x: r.right + gap, y: r.top, fits: r.right + gap + w <= vw - margin };
      if (side === "bottom") return { x: r.left, y: r.bottom + gap, fits: r.bottom + gap + h <= vh - margin };
      return { x: r.left, y: r.top - gap - h, fits: r.top - gap - h >= margin };
    };
    const order = orders[placement];
    const chosen = order.map(at).find((c) => c.fits) ?? at(placement);
    pos = {
      x: Math.max(margin, Math.min(chosen.x, vw - w - margin)),
      y: Math.max(margin, Math.min(chosen.y, vh - h - margin)),
    };
  }

  onMount(() => {
    if (sheetLayout.current) return;
    place();
    // Focus first action.
    void tick().then(() => {
      const first = panel?.querySelector<HTMLElement>(focusable);
      (first ?? panel)?.focus({ preventScroll: true });
    });
    const update = (): void => {
      place();
    };
    // Outside press closes (trigger handles its own click).
    const outside = (e: PointerEvent): void => {
      const target = e.target as Node;
      if (panel?.contains(target) || anchor.contains(target)) return;
      onClose();
    };
    // Re-place on content resize.
    const grown = new ResizeObserver(update);
    if (panel) grown.observe(panel);
    window.addEventListener("resize", update);
    window.addEventListener("scroll", update, true);
    document.addEventListener("pointerdown", outside, true);
    return () => {
      grown.disconnect();
      window.removeEventListener("resize", update);
      window.removeEventListener("scroll", update, true);
      document.removeEventListener("pointerdown", outside, true);
      // Restore focus to the trigger unless moved elsewhere.
      const active = document.activeElement;
      if (!active || active === document.body || panel?.contains(active)) anchor.focus({ preventScroll: true });
    };
  });

  $effect(() => {
    if (sheetLayout.current) return;
    return onBack(() => {
      onClose();
      return true;
    });
  });

  function onKey(e: KeyboardEvent): void {
    if (e.key === "Escape") {
      e.stopPropagation();
      onClose();
      return;
    }
    trapTab(e, panel);
  }
</script>

{#if sheetLayout.current}
  <BottomSheet {label} {onClose}>
    <div class="pv-popover__sheetbody">{@render children()}</div>
  </BottomSheet>
{:else}
  <div
    bind:this={panel}
    class="pv-popover pv-pop"
    role="dialog"
    tabindex="-1"
    aria-labelledby={labelledBy}
    style:left="{pos?.x ?? 0}px"
    style:top="{pos?.y ?? 0}px"
    style:visibility={pos ? "visible" : "hidden"}
    onkeydown={onKey}
  >
    {@render children()}
  </div>
{/if}
