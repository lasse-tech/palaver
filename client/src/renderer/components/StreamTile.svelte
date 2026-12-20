<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { untrack } from "svelte";
  import { t } from "../lib/i18n.svelte";
  import { settings } from "../lib/settings.svelte";
  import { frameOf } from "../lib/share";
  import type { ScreenShare, Voice } from "../lib/voice.svelte";
  import StreamDebugPanel from "./StreamDebugPanel.svelte";
  import VideoTrack from "./VideoTrack.svelte";
  import Badge from "./ui/Badge.svelte";
  import Icon from "./ui/Icon.svelte";
  import IconButton from "./ui/IconButton.svelte";

  interface Props {
    voice: Voice;
    screen: ScreenShare;
    /** Stage size instead of small preview. */
    expanded: boolean;
    onToggleExpand: () => void;
  }

  let { voice, screen: s, expanded, onToggleExpand }: Props = $props();

  let tile = $state<HTMLElement>();
  let fullscreen = $state(false);

  const choice = $derived(voice.watchFor(s.identity));
  const label = $derived(t("voice.screenOf", { name: s.name }));

  /** Live <video>; source of the last frame on stop. */
  let live = $state<HTMLVideoElement>();

  /** Stores the first received frame as the still. */
  function takeStill(video: HTMLVideoElement): void {
    const sid = s.sid;
    frameOf(video).then(
      (frame) => {
        voice.setStill(s.identity, sid, frame);
      },
      () => {
        voice.setStill(s.identity, sid, null);
      },
    );
  }

  /** Keeps the frame shown now as the still. */
  async function keepFrame(video: HTMLVideoElement): Promise<void> {
    const sid = s.sid;
    const frame = await frameOf(video).catch(() => null);
    if (frame) voice.setStill(s.identity, sid, frame);
  }

  /** Stops playing; keeps the last frame as the still. */
  async function stop(): Promise<void> {
    if (live) await keepFrame(live);
    voice.setPlaying(s.identity, false);
  }

  // Own preview paused in the background: the last frame, not the first, stays visible (before the <video> goes).
  let wasPaused = untrack(() => s.paused);
  $effect.pre(() => {
    const paused = s.paused;
    if (paused && !wasPaused && live) void keepFrame(live);
    wasPaused = paused;
  });

  function toggleFullscreen(): void {
    if (document.fullscreenElement) void document.exitFullscreen();
    else void tile?.requestFullscreen();
  }

</script>

<svelte:document onfullscreenchange={() => (fullscreen = document.fullscreenElement === tile)} />

<div
  bind:this={tile}
  class={["pv-tile", "pv-tile--screen", "stream", expanded && "expanded", fullscreen && "full"]}
  role="group"
  aria-label={label}
>
  {#if s.track && !s.paused}
    <div class="pv-tile__screen"><VideoTrack track={s.track} {label} bind:element={live} /></div>
  {:else if s.still}
    <div class="pv-tile__screen"><img class="still" src={s.still} alt="" /></div>
  {/if}
  {#if s.capture}
    <!-- Transparent one-frame capture for the still. -->
    <div class="capture" aria-hidden="true"><VideoTrack track={s.capture} label="" onFrame={takeStill} /></div>
  {/if}

  <!-- Overlay rows: badge and controls, note, name. -->
  <div class="overlay">
    <div class="top">
      <Badge tone="live" dot>{t("voice.liveBadge")}</Badge>
      <div class="controls" role="toolbar" aria-label={t("stream.controls")}>
        {#if !s.isLocal}
          {#if s.hasAudio}
            <IconButton
              icon={choice.audio ? "speaker" : "speaker-off"}
              size="sm"
              label={choice.audio ? t("stream.audioOff") : t("stream.audioOn")}
              pressed={!choice.audio}
              onclick={() => {
                voice.setWatch(s.identity, { audio: !choice.audio });
              }}
            />
          {/if}
        {:else}
          <IconButton
            icon={choice.background ? "eye" : "eye-off"}
            size="sm"
            label={choice.background ? t("stream.previewBackgroundOff") : t("stream.previewBackgroundOn")}
            pressed={choice.background}
            onclick={() => {
              voice.setWatch(s.identity, { background: !choice.background });
            }}
          />
        {/if}
        {#if s.playing}
          <IconButton
            icon="x"
            size="sm"
            label={s.isLocal ? t("stream.previewStop") : t("stream.stop")}
            onclick={() => {
              void stop();
            }}
          />
        {/if}
        {#if !fullscreen}
          <IconButton
            icon={expanded ? "shrink" : "expand"}
            size="sm"
            label={expanded ? t("stream.shrink") : t("stream.expand")}
            onclick={onToggleExpand}
          />
        {/if}
        <IconButton
          icon={fullscreen ? "fullscreen-exit" : "fullscreen"}
          size="sm"
          label={fullscreen ? t("stream.fullscreenExit") : t("stream.fullscreen")}
          onclick={toggleFullscreen}
        />
      </div>
    </div>
    <div class="middle">
      {#if !s.playing}
        <button
          type="button"
          class="play"
          title={s.isLocal ? t("stream.previewPlay") : t("stream.play")}
          aria-label={s.isLocal ? t("stream.previewPlay") : t("stream.play")}
          onclick={() => {
            voice.setPlaying(s.identity, true);
          }}
        >
          <Icon name="play" size={28} />
        </button>
      {:else if s.paused}
        <div class="pv-stream__pausednote">
          <Icon name="eye-off" size={24} />
          <strong>{t("stream.previewPausedShort")}</strong>
          <span>{t("stream.previewPaused")}</span>
        </div>
      {/if}
    </div>
    <span class="pv-tile__label"><span class="name">{label}</span></span>
  </div>
  {#if fullscreen && settings.current.shareStats}
    <!-- Only the tile is fullscreen; the call's panel stays behind it. -->
    <div class="debug"><StreamDebugPanel {voice} /></div>
  {/if}
</div>

<style>
  /* Small preview (16:10) by default. */
  .stream {
    min-width: 0;
    container-type: size;
  }

  /* On the stage (StageTiles' .featured): 16:9, as large as fits. */
  .expanded {
    flex: none;
    aspect-ratio: 16 / 9;
    width: min(100cqw, 100cqh * 16 / 9);
  }

  .full {
    border-radius: 0;
  }

  /* Bottom right, clear of the name label. */
  .debug {
    position: absolute;
    right: var(--space-3);
    bottom: var(--space-3);
    max-width: 50%;
  }

  .overlay {
    position: absolute;
    inset: 0;
    display: grid;
    grid-template-rows: auto minmax(0, 1fr) auto;
    gap: var(--space-1);
    padding: var(--space-2);
    pointer-events: none;
  }

  /* Name label in the bottom row. */
  .overlay :global(.pv-tile__label) {
    position: static;
    justify-self: start;
  }

  .middle {
    min-height: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: hidden;
  }

  .still {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: contain;
  }

  .capture {
    position: absolute;
    inset: 0;
    opacity: 0;
    pointer-events: none;
  }

  .play {
    display: grid;
    place-items: center;
    width: 56px;
    height: 56px;
    padding: 0;
    border: none;
    border-radius: 50%;
    background: color-mix(in srgb, var(--bg-200) 80%, transparent);
    color: var(--fg);
    cursor: pointer;
    pointer-events: auto;
  }

  .play:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .play:hover {
      background: var(--bg-200);
    }
  }


  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--space-1);
  }

  /* Top-right controls on hover/focus (always on touch); hidden ones keep their space. */
  .controls {
    display: flex;
    visibility: hidden;
    flex-wrap: wrap;
    justify-content: flex-end;
    margin-left: auto;
    pointer-events: auto;
    align-items: center;
    gap: 2px;
    padding: 2px;
    background: var(--bg-100);
    border: 1px solid var(--line-strong);
    border-radius: var(--pv-radius-md);
    box-shadow: var(--shadow-pop);
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .stream:hover .controls {
      visibility: visible;
    }
  }

  @media (hover: none) and (pointer: coarse) {
    .controls {
      visibility: visible;
    }
  }

  .stream:focus-within .controls {
    visibility: visible;
  }

  /* TV (data-tv, Xbox): no hover, and hidden controls cannot take the controller's focus. */
  :global(:root[data-tv]) .controls {
    visibility: visible;
  }
</style>
