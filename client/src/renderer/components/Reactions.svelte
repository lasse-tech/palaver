<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import type { Mentionable } from "../lib/markup";
  import type { Chip } from "../lib/timeline";

  interface Props {
    reactions: Chip[];
    members: Mentionable[];
    disabled: boolean;
    onReact: (emoji: string) => void;
  }

  let { reactions, members, disabled, onReact }: Props = $props();

  function reactedBy(c: Chip): string {
    const names = c.users.map((id) => members.find((m) => m.id === id)?.display_name ?? "?");
    return t("text.reactedBy", { emoji: c.emoji, names: names.join(", ") });
  }
</script>

<div class="reactions">
  {#each reactions as c (c.emoji)}
    <button
      type="button"
      class={["reaction", c.mine !== null && "mine"]}
      aria-pressed={c.mine !== null}
      {disabled}
      title={reactedBy(c)}
      onclick={() => {
        onReact(c.emoji);
      }}
    >
      <span class="emoji">{c.emoji}</span>
      <span class="count">{c.users.length}</span>
    </button>
  {/each}
</div>

<style>
  .reactions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
    margin-top: var(--space-1);
  }

  .reaction {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    height: 26px;
    padding: 0 var(--space-2);
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-pill);
    background: var(--bg-300);
    color: var(--fg-muted);
    font: 600 var(--pv-ts-caption) var(--pv-sans);
    cursor: pointer;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .reaction:hover:not(:disabled) {
      background: var(--bg-400);
      color: var(--fg);
    }
  }

  .reaction:disabled {
    cursor: default;
  }

  .reaction:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  .reaction.mine {
    border-color: var(--brass);
    background: var(--brass-tint);
    color: var(--brass-text);
  }

  /* colour emoji first, as in the picker */
  .emoji {
    font-family: "Noto Color Emoji", "Apple Color Emoji", "Segoe UI Emoji", sans-serif;
    font-size: 15px;
  }
</style>
