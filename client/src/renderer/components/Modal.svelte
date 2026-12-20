<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  import { onBack } from "../lib/back";
  import { trapTab } from "../lib/focus-trap";
  import { rise, scrim, sheetLayout } from "../lib/motion";
  import { pointer } from "../lib/pointer.svelte";

  interface Props {
    title: string;
    wide?: boolean;
    /** False while loading: hidden until ready or revealAfter elapsed. */
    ready?: boolean;
    onClose: () => void;
    children: Snippet;
    actions: Snippet;
  }

  let { title, wide = false, ready = true, onClose, children, actions }: Props = $props();

  const revealAfter = 400;
  let waited = $state(false);
  const visible = $derived(ready || waited);

  $effect(() => {
    if (ready) return;
    const timer = setTimeout(() => (waited = true), revealAfter);
    return () => {
      clearTimeout(timer);
    };
  });

  const id = `modal-${Math.random().toString(36).slice(2)}`;

  let panel = $state<HTMLDivElement>();

  // Focus [data-autofocus] or the first control; not on touch (#18).
  $effect(() => {
    if (pointer.touch || !visible) return;
    const target =
      panel?.querySelector<HTMLElement>("[data-autofocus]") ??
      panel?.querySelector<HTMLElement>("input:not([hidden]), select, button:not(:disabled)");
    target?.focus({ preventScroll: true });
  });

  // Android back closes.
  $effect(() =>
    onBack(() => {
      // Inside a server view that is not shown (several servers): not this dialog's back.
      if (!panel || panel.getClientRects().length === 0) return false;
      onClose();
      return true;
    }),
  );

  function onKey(e: KeyboardEvent): void {
    if (e.key !== "Escape") {
      trapTab(e, panel);
      return;
    }
    // A dialog over another (e.g. over the settings) closes alone.
    e.stopPropagation();
    onClose();
  }

  // Scrim tap closes sheets only.
  function onScrim(e: MouseEvent): void {
    if (sheetLayout.current && e.target === e.currentTarget) onClose();
  }
</script>

<div
  class="modal-backdrop"
  role="presentation"
  onkeydown={onKey}
  onclick={onScrim}
  style:visibility={visible ? null : "hidden"}
  in:scrim|global
  out:scrim|global={{ out: true }}
>
  <div
    class="modal"
    class:wide
    role="dialog"
    aria-modal="true"
    aria-labelledby={id}
    bind:this={panel}
    in:rise|global
    out:rise|global={{ out: true }}
  >
    <h2 {id} class="title-md">{title}</h2>
    {@render children()}
    <div class="actions">{@render actions()}</div>
  </div>
</div>

<style>
  .wide {
    width: min(820px, 100%);
  }
</style>
