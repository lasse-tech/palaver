<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import { fitTiles } from "../lib/tiles";
  import type { Voice, VoiceMember } from "../lib/voice.svelte";
  import CameraTile from "./CameraTile.svelte";
  import MemberTile from "./MemberTile.svelte";
  import StreamTile from "./StreamTile.svelte";
  import VideoTrack from "./VideoTrack.svelte";
  import Icon from "./ui/Icon.svelte";
  import IconButton from "./ui/IconButton.svelte";
  import VoiceTile from "./ui/VoiceTile.svelte";

  // The call's tiles: one expanded stream or camera above a strip (StreamStage), or all as a grid;
  // a 1:1 call with a camera on: the other person across the stage, the own camera small bottom right.

  interface Props {
    voice: Voice;
    avatarOf: (m: VoiceMember) => string | undefined;
    /** The expanded screen's identity, or cameraKey of a member; null: none. */
    expandedScreen: string | null;
    onExpand: (identity: string | null) => void;
    run: (action: () => Promise<void>) => Promise<void>;
    /** A 1:1 call (direct message). */
    direct?: boolean;
  }

  let { voice, avatarOf, expandedScreen, onExpand, run, direct = false }: Props = $props();

  const self = $derived(voice.members.find((m) => m.isLocal));
  const peer = $derived(voice.members.find((m) => !m.isLocal));
  const duo = $derived(
    direct && voice.screens.length === 0 && voice.members.length === 2 && voice.members.some((m) => m.camera !== null),
  );
  /** Own picture large, the other person's small. */
  let swapped = $state(false);
  const big = $derived(swapped && self?.camera ? self : peer);
  const small = $derived(big === self ? peer : self);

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

{#if duo && big}
  <div class="duo">
    <div class={["main", big.speaking && "speaking"]}>
      {#if big.camera}
        <VideoTrack track={big.camera} label={t("voice.cameraOf", { name: big.name })} cover mirror={big.isLocal && !voice.cameraAway} />
      {:else}
        <VoiceTile name={big.name} avatar={avatarOf(big)} speaking={big.speaking} muted={!big.micOn} guest={big.guest} />
      {/if}
      {#if big.camera}
        <span class="pv-tile__label">
          {#if !big.micOn}<Icon name="mic-off" size={14} label={t("voice.muted")} />{/if}
          <span class="name">{big.name}</span>
        </span>
      {/if}
    </div>
    {#if small?.camera}
      <button
        type="button"
        class="pip"
        aria-label={t("voice.cameraOf", { name: small.name })}
        aria-pressed={swapped}
        onclick={() => (swapped = !swapped)}
      >
        <VideoTrack track={small.camera} label="" mirror={small.isLocal && !voice.cameraAway} />
      </button>
    {/if}
    {#if self?.camera && voice.cameras > 1}
      <div class="flip">
        <IconButton icon="camera-flip" size="sm" label={t("voice.cameraFlip")} onclick={() => void run(() => voice.flipCamera())} />
      </div>
    {/if}
  </div>
{:else if expanded ?? expandedMember?.camera}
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
  /* 1:1 call: the other person fills the stage. */
  .duo {
    position: relative;
    flex: 1;
    min-height: 0;
    container-type: size;
    border-radius: var(--pv-radius-lg);
    background: var(--coal);
    overflow: hidden;
  }

  .main {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .main > :global(.pv-tile) {
    width: min(100%, 360px);
  }

  .speaking::after {
    content: "";
    position: absolute;
    inset: 0;
    border: 2px solid var(--pulse);
    border-radius: inherit;
    pointer-events: none;
  }

  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* Small picture: bottom right, in its own aspect ratio (portrait phone, landscape webcam). */
  .pip {
    position: absolute;
    right: var(--space-3);
    bottom: var(--space-3);
    width: min(32cqw, 240px);
    max-height: 40cqh;
    padding: 0;
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    background: var(--bg-0);
    box-shadow: var(--shadow-pop);
    overflow: hidden;
    cursor: pointer;
  }

  .pip :global(video) {
    height: auto;
    max-height: 40cqh;
  }

  .pip:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  .flip {
    position: absolute;
    top: var(--space-2);
    right: var(--space-2);
    padding: 2px;
    background: var(--bg-100);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
  }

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
