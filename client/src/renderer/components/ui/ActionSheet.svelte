<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { SheetAction, SheetItem } from "../../lib/menu";
  import BottomSheet from "./BottomSheet.svelte";
  import Icon from "./Icon.svelte";

  // Design system ActionSheet (phones, long press); destructive items last.

  interface Props {
    label: string;
    items: SheetItem[];
    /** A quick row of reactions on top; empty: none. */
    reactions?: string[];
    onReact?: ((emoji: string) => void) | undefined;
    /** A line of text at the end, not selectable. */
    note?: string | undefined;
    /** Visible title; else label is for screen readers only. */
    title?: string | undefined;
    /** A line on top: what holds before choosing (e.g. a picture's format). */
    lead?: string | undefined;
    onClose: () => void;
  }

  let { label, items, reactions = [], onReact, note, title, lead, onClose }: Props = $props();

  /** The action first: closing drops the state it may still read. */
  function select(item: SheetAction): void {
    item.onSelect();
    onClose();
  }
</script>

<BottomSheet {title} {label} {onClose}>
  {#if lead}<p class="pv-avpick__hint">{lead}</p>{/if}
  {#if reactions.length > 0 && onReact}
    <div class="pv-sheet__quick">
      {#each reactions as emoji (emoji)}
        <button
          type="button"
          class="pv-sheet__emoji emoji"
          aria-label={emoji}
          onclick={() => {
            onReact(emoji);
            onClose();
          }}>{emoji}</button
        >
      {/each}
    </div>
  {/if}
  <div class="pv-sheet__list" role="menu" aria-label={label}>
    {#each items as item, i (i)}
      {#if item.separator}
        <div class="sep" role="separator"></div>
      {:else}
        <button
          type="button"
          role="menuitem"
          class={["pv-sheet__item", item.danger && "pv-sheet__item--danger"]}
          onclick={() => {
            select(item);
          }}
        >
          {#if item.icon}<Icon name={item.icon} size={22} />{/if}
          <span class="text">
            <span>{item.label}</span>
            {#if item.hint}<span class="hint">{item.hint}</span>{/if}
          </span>
        </button>
      {/if}
    {/each}
  </div>
  {#if note}<p class="note">{note}</p>{/if}
</BottomSheet>

<style>
  .emoji {
    font-family: var(--font-emoji);
  }

  .text {
    display: flex;
    flex-direction: column;
    padding-block: var(--space-2);
  }

  .hint {
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }

  .note {
    margin: var(--space-2) var(--space-3) 0;
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }

  .sep {
    height: 1px;
    margin: var(--space-1) var(--space-3);
    background: var(--line);
  }
</style>
