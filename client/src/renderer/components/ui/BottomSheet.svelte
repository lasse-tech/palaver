<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  import { onBack } from "../../lib/back";
  import { rise, scrim } from "../../lib/motion";

  // The design system's BottomSheet; scrim tap, Escape and Android back close it.

  interface Props {
    /** Visible title; else label is for screen readers only. */
    title?: string | undefined;
    label?: string | undefined;
    onClose: () => void;
    children: Snippet;
  }

  let { title, label, onClose, children }: Props = $props();

  let panel = $state<HTMLDivElement>();

  // Moves focus in; restores it on close.
  $effect(() => {
    const before = document.activeElement;
    panel?.focus({ preventScroll: true });
    return () => {
      if (before instanceof HTMLElement) before.focus({ preventScroll: true });
    };
  });

  $effect(() =>
    onBack(() => {
      // Inside a server view that is not shown (several servers): not this dialog's back.
      if (!panel || panel.getClientRects().length === 0) return false;
      onClose();
      return true;
    }),
  );

  function onKey(e: KeyboardEvent): void {
    if (e.key !== "Escape") return;
    e.stopPropagation();
    onClose();
  }

  function onScrim(e: MouseEvent): void {
    if (e.target === e.currentTarget) onClose();
  }
</script>

<div
  class="pv-sheet"
  role="presentation"
  onclick={onScrim}
  onkeydown={onKey}
  in:scrim|global
  out:scrim|global={{ out: true }}
>
  <div
    class="pv-sheet__panel"
    role="dialog"
    aria-modal="true"
    aria-label={label ?? title}
    tabindex="-1"
    bind:this={panel}
    in:rise|global
    out:rise|global={{ out: true }}
  >
    <div class="pv-sheet__handle" aria-hidden="true"></div>
    {#if title}<h2 class="pv-sheet__title">{title}</h2>{/if}
    <div class="pv-sheet__body">{@render children()}</div>
  </div>
</div>

<style>
  .pv-sheet__panel:focus {
    outline: none;
  }
</style>
