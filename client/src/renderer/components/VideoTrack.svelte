<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { VideoTrack } from "livekit-client";
  import { untrack } from "svelte";

  interface Props {
    track: VideoTrack;
    label: string;
    /** Fills its box, cropped (cameras), instead of showing everything. */
    cover?: boolean;
    /** Own front camera: as in a mirror. */
    mirror?: boolean;
    /** The <video> element, for taking a frame of it. */
    element?: HTMLVideoElement | undefined;
    /** Called once, with the element, when the first frame is shown. */
    onFrame?: (video: HTMLVideoElement) => void;
  }

  let { track, label, cover = false, mirror = false, element = $bindable(), onFrame }: Props = $props();

  // Reattaches only on a new track or element.
  const current = $derived(track);

  $effect(() => {
    const el = element;
    const source = current;
    if (!el) return;
    source.attach(el);
    let handle: number | null = null;
    const done = untrack(() => onFrame);
    if (done) {
      handle = el.requestVideoFrameCallback(() => {
        handle = null;
        done(el);
      });
    }
    return () => {
      if (handle !== null) el.cancelVideoFrameCallback(handle);
      source.detach(el);
    };
  });
</script>

<video bind:this={element} class:cover class:mirror muted playsinline aria-label={label}></video>

<style>
  video {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: contain;
    /* Own compositing layer (#49). */
    will-change: transform;
    transform: translateZ(0);
    contain: paint;
  }

  .cover {
    object-fit: cover;
  }

  .mirror {
    transform: scaleX(-1) translateZ(0);
  }
</style>
