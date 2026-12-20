<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "../../lib/i18n.svelte";

  // Hint bubble pointing at its control; not in the design system yet.

  interface Props {
    text: string;
    /** Hint visible. */
    open: boolean;
    /** Alignment side: start (left controls) or end (right controls). */
    align?: "start" | "end";
    /** Close button or timeout. */
    onClose: () => void;
    children: Snippet;
  }

  let { text, open, align = "start", onClose, children }: Props = $props();

  /** Control width; the tip points at its middle. */
  let width = $state(0);

  $effect(() => {
    if (!open) return;
    const timer = setTimeout(onClose, 8000);
    return () => {
      clearTimeout(timer);
    };
  });
</script>

<span class="anchor" bind:clientWidth={width} style:--tip="{width / 2 - 1}px">
  {@render children()}
  {#if open}
    <span class={["bubble", align]} role="status">
      <span>{text}</span>
      <button type="button" class="close" aria-label={t("common.close")} onclick={onClose}>×</button>
    </span>
  {/if}
</span>

<style>
  .anchor {
    position: relative;
    display: inline-flex;
  }

  .bubble {
    position: absolute;
    bottom: calc(100% + 10px);
    z-index: 10;
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
    width: max-content;
    max-width: 260px;
    padding: var(--space-2) var(--space-2) var(--space-2) var(--space-3);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    background: var(--bg-100);
    box-shadow: var(--shadow-pop);
    color: var(--fg);
    font: 400 var(--pv-ts-label) var(--pv-sans);
    white-space: normal;
  }

  .start {
    left: -4px;
  }

  .end {
    right: -4px;
  }

  /* Tip, pointing down at the control's middle. */
  .bubble::after {
    content: "";
    position: absolute;
    top: 100%;
    width: 10px;
    height: 10px;
    border-right: 1px solid var(--line-strong);
    border-bottom: 1px solid var(--line-strong);
    background: var(--bg-100);
    transform: translateY(-5px) rotate(45deg);
  }

  .start::after {
    left: var(--tip);
  }

  .end::after {
    right: var(--tip);
  }

  .close {
    flex: none;
    width: 20px;
    height: 20px;
    padding: 0;
    border: 0;
    border-radius: var(--pv-radius-sm);
    background: transparent;
    color: var(--fg-muted);
    font: 500 16px/20px var(--pv-sans);
    cursor: pointer;
  }

  .close:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 1px;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .close:hover {
      color: var(--fg);
      background: var(--bg-300);
    }
  }
</style>
