<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { fitTiles } from "../lib/tiles";
  import type { Voice, VoiceMember } from "../lib/voice.svelte";
  import CameraTile from "./CameraTile.svelte";
  import MemberTile from "./MemberTile.svelte";
  import StreamTile from "./StreamTile.svelte";

  // The call's tiles: one expanded stream or camera above a strip (StreamStage), or all as a grid.

  interface Props {
    voice: Voice;
    avatarOf: (m: VoiceMember) => string | undefined;
    /** The expanded screen's identity, or cameraKey of a member; null: none. */
    expandedScreen: string | null;
    onExpand: (identity: string | null) => void;
    run: (action: () => Promise<void>) => Promise<void>;
  }

  let { voice, avatarOf, expandedScreen, onExpand, run }: Props = $props();

  const cameraKey = (m: VoiceMember): string => `camera:${m.identity}`;

  const expanded = $derived(voice.screens.find((s) => s.identity === expandedScreen) ?? null);
  const expandedMember = $derived(voice.members.find((m) => m.camera && cameraKey(m) === expandedScreen) ?? null);

  /** Gap of the fitted tiles, in CSS pixels (.fitted). */
  const gap = 12;
  let width = $state(0);
  let height = $state(0);
  const video = $derived(voice.members.some((m) => m.cameraOn));
  const tileWidth = $derived(video ? fitTiles(voice.screens.length + voice.members.length, width, height, gap) : null);
</script>

{#if expanded ?? expandedMember?.camera}
  <!-- 16:9, as wide as the stage allows, no higher than the room above the strip. -->
  <div class="featured">
    {#if expanded}
      <StreamTile {voice} screen={expanded} expanded onToggleExpand={() => { onExpand(null); }} />
    {:else if expandedMember?.camera}
      <CameraTile {voice} member={expandedMember} track={expandedMember.camera} expanded onToggleExpand={() => { onExpand(null); }} {run} />
    {/if}
  </div>
  <div class="strip">
    {#each voice.screens.filter((s) => s.identity !== expanded?.identity) as s (s.identity)}
      <StreamTile {voice} screen={s} expanded={false} onToggleExpand={() => { onExpand(s.identity); }} />
    {/each}
    {#each voice.members.filter((m) => m.identity !== expandedMember?.identity) as m (m.identity)}
      <MemberTile {voice} member={m} avatar={avatarOf(m)} onExpand={() => { onExpand(cameraKey(m)); }} {run} />
    {/each}
  </div>
{:else}
  <div class="fit" bind:clientWidth={width} bind:clientHeight={height}>
    <div class={tileWidth === null ? "tiles" : "fitted"} style:--tile-width={tileWidth === null ? undefined : `${String(tileWidth)}px`}>
      {#each voice.screens as s (s.identity)}
        <StreamTile {voice} screen={s} expanded={false} onToggleExpand={() => { onExpand(s.identity); }} />
      {/each}
      {#each voice.members as m (m.identity)}
        <MemberTile {voice} member={m} avatar={avatarOf(m)} onExpand={() => { onExpand(cameraKey(m)); }} {run} />
      {/each}
    </div>
  </div>
{/if}

<style>
  .featured {
    flex: 1;
    min-height: 0;
    container-type: size;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  /* Cameras on: all tiles as large as fit together, centred. */
  .fit {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  .fitted {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
    align-content: center;
    justify-content: center;
    overflow: hidden;
  }

  .fitted > :global(.pv-tile) {
    flex: none;
    width: var(--tile-width);
    min-width: 0;
  }

  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
    /* Rows as high as their tiles; the grid scrolls. */
    grid-auto-rows: max-content;
    gap: var(--space-3);
    align-content: start;
    overflow: auto;
  }

  .strip {
    display: flex;
    gap: var(--space-3);
    overflow-x: auto;
  }

  .strip > :global(.pv-tile) {
    flex: 0 0 180px;
  }

  /* Phones: streams across the width, voice tiles in two columns. */
  @media (width < 700px) {
    .tiles {
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: var(--space-2);
    }

    .tiles > :global(.stream) {
      grid-column: 1 / -1;
    }
  }
</style>
