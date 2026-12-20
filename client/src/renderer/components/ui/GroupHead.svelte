<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import Icon from "./Icon.svelte";

  interface Props {
    label: string;
    /** The section's channels are folded away. */
    folded: boolean;
    onToggle: () => void;
  }

  let { label, folded, onToggle }: Props = $props();
</script>

<!-- Sidebar section title; click toggles folding. -->
<h2 class="overline">
  <button type="button" class="group-toggle" aria-expanded={!folded} onclick={onToggle}>
    <span class={["chevron", folded && "folded"]}><Icon name="chevron-down" size={14} /></span>
    {label}
  </button>
</h2>

<style>
  h2 {
    margin: 0;
  }

  .group-toggle {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    margin-left: calc(-1 * var(--space-1));
    padding: 2px var(--space-1);
    border: 0;
    border-radius: var(--pv-radius-sm);
    background: none;
    color: inherit;
    font: inherit;
    letter-spacing: inherit;
    text-transform: inherit;
    cursor: pointer;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .group-toggle:hover {
      color: var(--fg);
    }
  }

  .group-toggle:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 1px;
  }

  .chevron {
    display: inline-flex;
    transition: transform 120ms ease;
  }

  .chevron.folded {
    transform: rotate(-90deg);
  }

  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }</style>
