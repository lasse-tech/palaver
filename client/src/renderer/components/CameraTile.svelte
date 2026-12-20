<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { VideoTrack as LkVideoTrack } from "livekit-client";

  import { t } from "../lib/i18n.svelte";
  import { pointer } from "../lib/pointer.svelte";
  import type { Voice, VoiceMember } from "../lib/voice.svelte";
  import VideoTrack from "./VideoTrack.svelte";
  import GuestBadge from "./ui/GuestBadge.svelte";
  import Icon from "./ui/Icon.svelte";
  import IconButton from "./ui/IconButton.svelte";

  // A member's tile with the camera on.

  interface Props {
    voice: Voice;
    member: VoiceMember;
    track: LkVideoTrack;
    /** Stage size: the whole picture, uncropped. */
    expanded: boolean;
    onToggleExpand: () => void;
    run: (action: () => Promise<void>) => Promise<void>;
  }

  let { voice, member: m, track, expanded, onToggleExpand, run }: Props = $props();
</script>

<div class={["pv-tile", "pv-tile--screen", "camera", m.speaking && "speaking", expanded && "expanded"]} role="group" aria-label={t("voice.cameraOf", { name: m.name })}>
  <div class="pv-tile__screen">
    <VideoTrack {track} label={t("voice.cameraOf", { name: m.name })} cover={!expanded} mirror={m.isLocal && !voice.cameraAway} />
  </div>
  {#if pointer.touch}
    <!-- Touch: the tile itself expands; buttons would cover the face. -->
    <button type="button" class="hit" aria-label={expanded ? t("stream.shrink") : t("stream.expand")} onclick={onToggleExpand}></button>
    {#if m.isLocal && voice.cameras > 1}
      <div class="controls">
        <IconButton icon="camera-flip" size="sm" label={t("voice.cameraFlip")} onclick={() => void run(() => voice.flipCamera())} />
      </div>
    {/if}
  {:else}
    <div class="controls">
      <IconButton
        icon={expanded ? "shrink" : "expand"}
        size="sm"
        label={expanded ? t("stream.shrink") : t("stream.expand")}
        onclick={onToggleExpand}
      />
    </div>
  {/if}
  <span class="pv-tile__label">
    {#if !m.micOn}<Icon name="mic-off" size={14} label={t("voice.muted")} />{/if}
    {#if m.isLocal && voice.deafened}<Icon name="headphones-off" size={14} label={t("voice.deafened")} />{/if}
    <span class="name">{m.name}</span>
    {#if m.guest}<GuestBadge />{/if}
  </span>
</div>

<style>
  /* On the stage (StageTiles' .featured): 16:9, as large as fits. */
  .expanded {
    flex: none;
    aspect-ratio: 16 / 9;
    width: min(100cqw, 100cqh * 16 / 9);
  }

  /* Speaking ring above the picture, which would cover the tile's outline. */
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

  .hit {
    position: absolute;
    inset: 0;
    padding: 0;
    border: none;
    border-radius: inherit;
    background: transparent;
  }

  .hit:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: -4px;
  }

  /* As in StreamTile: on hover and focus, always on touch and TV. */
  .controls {
    position: absolute;
    top: var(--space-2);
    right: var(--space-2);
    display: flex;
    visibility: hidden;
    gap: 2px;
    padding: 2px;
    background: var(--bg-100);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    box-shadow: var(--shadow-pop);
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .camera:hover .controls {
      visibility: visible;
    }
  }

  @media (hover: none) and (pointer: coarse) {
    .controls {
      visibility: visible;
    }
  }

  .camera:focus-within .controls,
  :global(:root[data-tv]) .controls {
    visibility: visible;
  }
</style>
