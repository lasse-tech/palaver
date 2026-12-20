<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { type EmojiGroup, emojiGroups, recentEmoji, rememberEmoji } from "../lib/emoji";
  import { i18n, t } from "../lib/i18n.svelte";
  import { pointer } from "../lib/pointer.svelte";

  interface Props {
    onPick: (emoji: string) => void;
    onClose: () => void;
    /** Anchor box for a floating panel; none: above the container. */
    anchor?: DOMRect | undefined;
  }

  let { onPick, onClose, anchor }: Props = $props();
  const float = $derived(anchor !== undefined);

  /** Where a floating panel goes (viewport pixels). */
  let place = $state<{ left: number; top: number } | null>(null);

  $effect(() => {
    const el = root;
    const r = anchor;
    if (!el || !r) return;
    const margin = 8;
    const w = el.offsetWidth;
    const h = el.offsetHeight;
    const below = r.bottom + 4 + h <= window.innerHeight - margin;
    const above = r.top - 4 - h >= margin;
    place = {
      left: Math.max(margin, Math.min(r.right - w, window.innerWidth - w - margin)),
      // Neither fits: clamped into the window.
      top: Math.max(
        margin,
        Math.min(below ? r.bottom + 4 : above ? r.top - 4 - h : window.innerHeight, window.innerHeight - h - margin),
      ),
    };
  });

  let groups = $state<EmojiGroup[]>([]);
  let failed = $state(false);
  let query = $state("");
  let recent = $state(recentEmoji());
  let root = $state<HTMLElement>();
  let grid = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();

  $effect(() => {
    emojiGroups(i18n.locale.startsWith("de") ? "de" : "en").then(
      (g) => (groups = g),
      () => (failed = true),
    );
  });

  $effect(() => {
    if (!pointer.touch) search?.focus();
  });

  /** Search hits across all groups, each emoji once. */
  const hits = $derived.by(() => {
    const q = query.trim().toLowerCase();
    if (!q) return null;
    const words = q.split(/\s+/);
    // Ranked: exact name, prefix, substring, tag; Unicode order within.
    const rank = (label: string): number => {
      const l = label.toLowerCase();
      if (l === q) return 0;
      if (l.startsWith(q)) return 1;
      return l.includes(q) ? 2 : 3;
    };
    return groups
      .flatMap((g) => g.emoji)
      .filter((e) => words.every((w) => e.search.includes(w)))
      .map((e, i) => ({ e, i, r: rank(e.label) }))
      .sort((a, b) => a.r - b.r || a.i - b.i)
      .map((x) => x.e);
  });

  const labels = $derived(new Map(groups.flatMap((g) => g.emoji.map((e) => [e.unicode, e.label] as const))));

  function pick(unicode: string): void {
    rememberEmoji(unicode);
    recent = recentEmoji();
    onPick(unicode);
  }

  function jump(key: string): void {
    grid?.querySelector(`[data-group="${key}"]`)?.scrollIntoView({ block: "start" });
  }

  function onKey(e: KeyboardEvent): void {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      onClose();
    } else if (e.key === "Enter" && e.target === search) {
      e.preventDefault();
      const first = hits?.[0];
      if (first) pick(first.unicode);
    }
  }

  function onPointer(e: PointerEvent): void {
    if (root && e.target instanceof Node && !root.contains(e.target)) onClose();
  }
</script>

<svelte:window onpointerdown={onPointer} />

<div
  class={["panel", float && "float"]}
  role="dialog"
  tabindex="-1"
  aria-label={t("emoji.title")}
  bind:this={root}
  style:left={place ? `${String(place.left)}px` : null}
  style:top={place ? `${String(place.top)}px` : null}
  style:visibility={float && !place ? "hidden" : null}
  onkeydown={onKey}
>
  <input
    class="search"
    type="search"
    placeholder={t("emoji.search")}
    aria-label={t("emoji.search")}
    bind:value={query}
    bind:this={search}
  />
  {#if !hits}
    <div class="tabs" role="toolbar" aria-label={t("emoji.groups")}>
      {#if recent.length > 0}
        <button type="button" class="tab" title={t("emoji.recent")} onclick={() => { jump("recent"); }}>🕘</button>
      {/if}
      {#each groups as g (g.key)}
        <button type="button" class="tab" title={g.label} onclick={() => { jump(g.key); }}>{g.emoji[0]?.unicode}</button>
      {/each}
    </div>
  {/if}
  <div class="grid" bind:this={grid}>
    {#if failed}
      <p class="note">{t("emoji.failed")}</p>
    {:else if groups.length === 0}
      <p class="note">{t("file.loading")}</p>
    {:else if hits}
      {#if hits.length === 0}<p class="note">{t("emoji.none")}</p>{/if}
      <div class="cells">
        {#each hits as e (e.unicode)}
          <button type="button" class="cell" title={e.label} aria-label={e.label} onclick={() => { pick(e.unicode); }}
            >{e.unicode}</button
          >
        {/each}
      </div>
    {:else}
      {#if recent.length > 0}
        <h3 data-group="recent">{t("emoji.recent")}</h3>
        <div class="cells">
          {#each recent as u (u)}
            {@const label = labels.get(u) ?? u}
            <button type="button" class="cell" title={label} aria-label={label} onclick={() => { pick(u); }}>{u}</button>
          {/each}
        </div>
      {/if}
      {#each groups as g (g.key)}
        <h3 data-group={g.key}>{g.label}</h3>
        <div class="cells">
          {#each g.emoji as e (e.unicode)}
            <button type="button" class="cell" title={e.label} aria-label={e.label} onclick={() => { pick(e.unicode); }}
              >{e.unicode}</button
            >
          {/each}
        </div>
      {/each}
    {/if}
  </div>
</div>

<style>
  .panel {
    position: absolute;
    left: 0;
    bottom: calc(100% + var(--space-2));
    z-index: 5;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    width: min(360px, calc(100vw - 2 * var(--space-4)));
    height: min(400px, 60vh);
    padding: var(--space-2);
    background: var(--bg-100);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    box-shadow: var(--shadow-pop);
  }

  .panel.float {
    position: fixed;
    right: auto;
    bottom: auto;
    z-index: 50;
  }

  .search {
    width: 100%;
  }

  .tabs {
    display: flex;
    justify-content: space-between;
    border-bottom: 1px solid var(--line);
    padding-bottom: var(--space-1);
  }

  .tab,
  .cell {
    padding: 0;
    border: 0;
    border-radius: var(--pv-radius-sm);
    background: transparent;
    /* Colour emoji fonts first. */
    font-family: "Noto Color Emoji", "Apple Color Emoji", "Segoe UI Emoji", sans-serif;
    cursor: pointer;
  }

  .tab {
    width: 30px;
    height: 30px;
    font-size: 18px;
    line-height: 30px;
  }

  .grid {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  h3 {
    position: sticky;
    top: 0;
    margin: 0;
    padding: var(--space-1) 2px;
    background: var(--bg-100);
    color: var(--fg-muted);
    font: 600 var(--pv-ts-caption) var(--pv-sans);
  }

  .cells {
    display: grid;
    grid-template-columns: repeat(auto-fill, 36px);
    justify-content: space-between;
  }

  .cell {
    width: 36px;
    height: 36px;
    font-size: 24px;
    line-height: 36px;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .tab:hover,
    .cell:hover {
      background: var(--bg-400);
    }
  }

  .tab:focus-visible,
  .cell:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: -2px;
  }

  .note {
    margin: var(--space-3);
    color: var(--fg-muted);
    text-align: center;
  }
</style>
