<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import type { Voice } from "../lib/voice.svelte";
  import StreamDebug from "./StreamDebug.svelte";

  // Stream stats panel (setting shareStats): own send and received screens.

  interface Props {
    voice: Voice;
  }

  let { voice }: Props = $props();

  // Own share first.
  const screens = $derived([...voice.screens].sort((a, b) => Number(b.isLocal) - Number(a.isLocal)));
</script>

<section class="panel" aria-label={t("stream.debug.title")}>
  <h2 class="pv-overline">{t("stream.debug.title")}</h2>
  {#if screens.length === 0}
    <p class="note">{t("stream.debug.none")}</p>
  {:else}
    <div class="screens">
      {#each screens as s (s.identity)}
        <StreamDebug screen={s} />
      {/each}
    </div>
  {/if}
</section>

<style>
  /* Framed like .pv-callbar; content width. */
  .panel {
    box-sizing: border-box;
    width: fit-content;
    max-width: 100%;
    max-height: 40vh;
    overflow: auto;
    padding: var(--space-2) var(--space-3);
    border-radius: var(--pv-radius-lg);
    background: var(--bg-100);
    border: 1px solid var(--line);
    box-shadow: var(--shadow-pop);
  }

  h2 {
    margin: 0;
    padding: 0 0 var(--space-2);
  }

  /* Screens side by side, content width. */
  .screens {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-3) var(--space-5);
  }

  .note {
    margin: 0;
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }
</style>
