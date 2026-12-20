<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- A name with each emoji in a fixed-width box (#94). -->
<script lang="ts">
  import { emojiRuns } from "../../lib/emoji";

  let { text }: { text: string } = $props();

  const runs = $derived(emojiRuns(text));
</script>

{#each runs as run, i (i)}{#if run.emoji}<span class="pv-emoji">{run.text}</span>{:else}{run.text}{/if}{/each}

<style>
  /* Wide as the emoji font's glyphs (Noto Color Emoji: 1.245em), centred. */
  .pv-emoji {
    display: inline-block;
    min-width: 1.25em;
    text-align: center;
    text-indent: 0;
  }
</style>
