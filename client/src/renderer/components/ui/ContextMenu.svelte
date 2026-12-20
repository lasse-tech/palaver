<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { tick } from "svelte";

  import Self from "./ContextMenu.svelte";
  import Icon from "./Icon.svelte";

  import type { MenuEntry, MenuItem } from "../../lib/menu";

  interface Props {
    /** Menu position (viewport pixels); clamped to fit. */
    x: number;
    y: number;
    label: string;
    items: MenuItem[];
    /** Opens upwards from y. */
    above?: boolean;
    /** x is the menu's right edge. */
    alignEnd?: boolean;
    /** Submenu: left edge to flip to if it does not fit at (x, y). */
    nested?: boolean;
    edge?: number;
    onClose: () => void;
    /** Submenus only: closes just this level. */
    onBack?: () => void;
  }

  let { x, y, label, items, above = false, alignEnd = false, nested = false, edge, onClose, onBack }: Props = $props();

  /** The open submenu: the entry's index and where it opens. */
  let open = $state<{ index: number; x: number; y: number; left: number } | null>(null);

  let menu = $state<HTMLElement>();
  let left = $state(0);
  let top = $state(0);

  // Clamps into the window; focuses the first entry.
  $effect(() => {
    const el = menu;
    if (!el) return;
    const margin = 8;
    const start = alignEnd ? x - el.offsetWidth : x;
    left = Math.max(margin, Math.min(start, window.innerWidth - el.offsetWidth - margin));
    const want = above ? y - el.offsetHeight : y;
    top = Math.max(margin, Math.min(want, window.innerHeight - el.offsetHeight - margin));
    // Submenu: flips left if it does not fit.
    if (nested && x + el.offsetWidth > window.innerWidth - margin) left = Math.max(margin, (edge ?? x) - el.offsetWidth);
    void tick().then(() => {
      el.querySelector<HTMLButtonElement>("button:not(:disabled)")?.focus();
    });
  });

  function entries(): HTMLButtonElement[] {
    return menu ? [...menu.querySelectorAll<HTMLButtonElement>("button:not(:disabled)")] : [];
  }

  function onKey(e: KeyboardEvent): void {
    const all = entries();
    const at = all.findIndex((b) => b === document.activeElement);
    const move = (to: number): void => {
      e.preventDefault();
      all[(to + all.length) % all.length]?.focus();
    };
    if (open) return; // the submenu handles its keys
    if ((e.key === "Escape" || e.key === "ArrowLeft") && onBack) {
      e.preventDefault();
      e.stopPropagation();
      onBack();
    } else if (e.key === "Escape" || e.key === "Tab") {
      e.preventDefault();
      e.stopPropagation();
      onClose();
    } else if (e.key === "ArrowRight" && document.activeElement instanceof HTMLButtonElement) {
      const index = Number(document.activeElement.dataset.index);
      const item = items[index];
      if (item && item !== "separator" && !("note" in item) && item.submenu) {
        e.preventDefault();
        openSub(index, document.activeElement);
      }
    } else if (e.key === "ArrowDown") move(at + 1);
    else if (e.key === "ArrowUp") move(at - 1);
    else if (e.key === "Home") move(0);
    else if (e.key === "End") move(all.length - 1);
  }

  function onPointer(e: PointerEvent): void {
    if (menu && e.target instanceof Node && !menu.contains(e.target)) onClose();
  }

  function choose(item: MenuEntry, index: number, el: HTMLElement): void {
    if (item.submenu) {
      openSub(index, el);
      return;
    }
    // The action first: closing drops the menu's state, which the action may still read (its member, its channel).
    item.onSelect?.();
    onClose();
  }

  function openSub(index: number, el: HTMLElement): void {
    const r = el.getBoundingClientRect();
    open = { index, x: r.right + 2, y: r.top - 4, left: r.left - 2 };
  }
</script>

<svelte:window onpointerdown={onPointer} onblur={onClose} onresize={onClose} />

<div
  class="menu"
  role="menu"
  tabindex="-1"
  aria-label={label}
  bind:this={menu}
  style:left="{left}px"
  style:top="{top}px"
  onkeydown={onKey}
  oncontextmenu={(e) => {
    e.preventDefault();
  }}
>
  {#each items as item, i (i)}
    {#if item === "separator"}
      <hr />
    {:else if "note" in item}
      <p class="note">{item.note}</p>
    {:else}
      <button
        type="button"
        role={item.checked === undefined ? "menuitem" : "menuitemradio"}
        aria-checked={item.checked}
        class={[item.danger && "danger", item.submenu && "has-sub", item.checked && "pv-menu__item--checked"]}
        disabled={item.disabled}
        data-index={i}
        aria-haspopup={item.submenu ? "menu" : undefined}
        aria-expanded={item.submenu ? open?.index === i : undefined}
        onclick={(e) => {
          choose(item, i, e.currentTarget);
        }}
        onmouseenter={(e) => {
          if (item.submenu) openSub(i, e.currentTarget);
          else if (open) open = null;
        }}
      >
        {#if item.icon}<Icon name={item.icon} size={16} />{/if}
        <span class="text">
          <span class={item.labelClass}>{item.label}</span>
          {#if item.hint}<span class="hint">{item.hint}</span>{/if}
        </span>
        {#if item.checked !== undefined}
          <span class="pv-menu__check" aria-hidden="true">{#if item.checked}<Icon name="check" size={16} />{/if}</span>
        {/if}
        {#if item.submenu}<span class="arrow"><Icon name="chevron-down" size={14} /></span>{/if}
      </button>
    {/if}
  {/each}
  {#if open}
    {@const sub = items[open.index]}
    {#if sub && sub !== "separator" && !("note" in sub) && sub.submenu}
      <Self
        nested
        x={open.x}
        y={open.y}
        edge={open.left}
        label={sub.label}
        items={sub.submenu}
        {onClose}
        onBack={() => {
          const index = open?.index;
          open = null;
          menu?.querySelector<HTMLButtonElement>(`button[data-index="${String(index)}"]`)?.focus();
        }}
      />
    {/if}
  {/if}
</div>

<style>
  .menu {
    position: fixed;
    z-index: 50;
    display: flex;
    flex-direction: column;
    min-width: 200px;
    max-width: 280px;
    padding: var(--space-1);
    background: var(--bg-100);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    box-shadow: var(--shadow-pop);
  }

  button {
    padding: 6px var(--space-2);
    border: 0;
    border-radius: var(--pv-radius-sm);
    background: transparent;
    color: var(--fg);
    font: 500 var(--pv-ts-label) var(--pv-sans);
    text-align: left;
    cursor: pointer;
  }

  button:focus-visible {
    outline: none;
    background: var(--bg-400);
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    button:hover:not(:disabled) {
      background: var(--bg-400);
    }
  }

  button:disabled {
    color: var(--fg-subtle);
    cursor: default;
  }

  .hint {
    display: block;
    color: var(--fg-muted);
    font: 400 var(--pv-ts-caption) var(--pv-sans);
  }

  .note {
    margin: var(--space-1) var(--space-2) 2px;
    color: var(--fg-muted);
    font: 400 var(--pv-ts-caption) var(--pv-sans);
  }

  button {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }

  .text {
    flex: 1;
    min-width: 0;
  }

  .arrow {
    display: inline-flex;
    transform: rotate(-90deg);
    color: var(--fg-muted);
  }

  .has-sub[aria-expanded="true"] {
    background: var(--bg-400);
  }

  .danger {
    color: var(--live);
  }

  hr {
    width: 100%;
    margin: var(--space-1) 0;
    border: 0;
    border-top: 1px solid var(--line);
  }
</style>
