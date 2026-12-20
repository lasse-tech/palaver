<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../../lib/i18n.svelte";
  import Modal from "../Modal.svelte";
  import Range from "./Range.svelte";

  // The round crop of a new profile picture: the picture under a circle, moved by dragging or the arrow keys, zoomed
  // by the slider, the wheel or two fingers. The square around the circle becomes the picture (the server keeps a
  // centred square, so nothing is cut again).

  interface Props {
    file: File;
    onCancel: () => void;
    onDone: (picture: File) => void;
  }

  let { file, onCancel, onDone }: Props = $props();

  /** Stage edge and the circle's margin in it, CSS px. */
  const stage = 280;
  const margin = 16;
  const circle = stage - 2 * margin;
  const maxZoom = 4;
  /** Edge of the picture handed on, px (the server stores 256). */
  const outSide = 512;
  /** Arrow key step, CSS px. */
  const keyStep = 8;

  let image = $state<HTMLImageElement | null>(null);
  let failed = $state(false);
  let zoom = $state(1);
  /** The picture's top left corner on the stage, CSS px. */
  let x = $state(0);
  let y = $state(0);

  $effect(() => {
    const url = URL.createObjectURL(file);
    const img = new Image();
    img.onload = () => {
      image = img;
      zoom = 1;
      const s = scaleAt(1, img);
      x = stage / 2 - (img.naturalWidth * s) / 2;
      y = stage / 2 - (img.naturalHeight * s) / 2;
    };
    img.onerror = () => (failed = true);
    img.src = url;
    return () => {
      URL.revokeObjectURL(url);
    };
  });

  /** CSS px per picture px: at zoom 1 the shorter side just fills the circle. */
  function scaleAt(z: number, img: HTMLImageElement | null = image): number {
    if (!img) return 1;
    return (circle / Math.min(img.naturalWidth, img.naturalHeight)) * z;
  }

  const scale = $derived(scaleAt(zoom));

  /** Keeps the circle covered. */
  function clamp(nx: number, ny: number, s = scale): { x: number; y: number } {
    if (!image) return { x: nx, y: ny };
    const w = image.naturalWidth * s;
    const h = image.naturalHeight * s;
    return {
      x: Math.min(margin, Math.max(margin + circle - w, nx)),
      y: Math.min(margin, Math.max(margin + circle - h, ny)),
    };
  }

  function moveTo(nx: number, ny: number): void {
    const c = clamp(nx, ny);
    x = c.x;
    y = c.y;
  }

  /** Zooms keeping the point (px, py) of the stage where it is. */
  function zoomTo(next: number, px = stage / 2, py = stage / 2): void {
    const z = Math.min(maxZoom, Math.max(1, next));
    const before = scale;
    const after = scaleAt(z);
    const c = clamp(px - ((px - x) / before) * after, py - ((py - y) / before) * after, after);
    zoom = z;
    x = c.x;
    y = c.y;
  }

  // Dragging with one pointer, pinching with two.
  let pointers: { id: number; x: number; y: number }[] = [];
  let pinch: { distance: number; zoom: number } | null = null;

  function distance(): number {
    const [a, b] = pointers;
    return a && b ? Math.hypot(a.x - b.x, a.y - b.y) : 0;
  }

  function down(e: PointerEvent): void {
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    pointers = [...pointers.filter((p) => p.id !== e.pointerId), { id: e.pointerId, x: e.clientX, y: e.clientY }];
    if (pointers.length === 2) pinch = { distance: distance(), zoom };
  }

  function move(e: PointerEvent): void {
    const last = pointers.find((p) => p.id === e.pointerId);
    if (!last) return;
    const dx = e.clientX - last.x;
    const dy = e.clientY - last.y;
    last.x = e.clientX;
    last.y = e.clientY;
    if (pinch && pointers.length === 2) {
      const d = distance();
      if (pinch.distance > 0) zoomTo((pinch.zoom * d) / pinch.distance);
      return;
    }
    moveTo(x + dx, y + dy);
  }

  function up(e: PointerEvent): void {
    pointers = pointers.filter((p) => p.id !== e.pointerId);
    if (pointers.length < 2) pinch = null;
  }

  function wheel(e: WheelEvent): void {
    e.preventDefault();
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
    zoomTo(zoom * Math.exp(-e.deltaY / 500), e.clientX - r.left, e.clientY - r.top);
  }

  function key(e: KeyboardEvent): void {
    const step: Record<string, [number, number]> = {
      ArrowLeft: [keyStep, 0],
      ArrowRight: [-keyStep, 0],
      ArrowUp: [0, keyStep],
      ArrowDown: [0, -keyStep],
    };
    const d = step[e.key];
    if (d) {
      e.preventDefault();
      moveTo(x + d[0], y + d[1]);
    } else if (e.key === "+" || e.key === "=") {
      e.preventDefault();
      zoomTo(zoom * 1.1);
    } else if (e.key === "-") {
      e.preventDefault();
      zoomTo(zoom / 1.1);
    }
  }

  let busy = $state(false);

  async function apply(): Promise<void> {
    if (!image) return;
    busy = true;
    try {
      const canvas = document.createElement("canvas");
      canvas.width = outSide;
      canvas.height = outSide;
      const ctx = canvas.getContext("2d");
      if (!ctx) return;
      ctx.imageSmoothingQuality = "high";
      const side = circle / scale;
      ctx.drawImage(image, (margin - x) / scale, (margin - y) / scale, side, side, 0, 0, outSide, outSide);
      const blob = await new Promise<Blob | null>((resolve) => {
        canvas.toBlob(resolve, "image/png");
      });
      if (blob) onDone(new File([blob], "avatar.png", { type: "image/png" }));
    } finally {
      busy = false;
    }
  }
</script>

<Modal title={t("profile.crop")} ready={image !== null || failed} onClose={onCancel}>
  {#if failed}
    <p class="error" role="alert">{t("error.invalid_image")}</p>
  {:else if image}
    <div class="crop">
      <button
        type="button"
        class="stage"
        style:width="{stage}px"
        style:height="{stage}px"
        aria-label={t("profile.cropArea")}
        onpointerdown={down}
        onpointermove={move}
        onpointerup={up}
        onpointercancel={up}
        onwheel={wheel}
        onkeydown={key}
      >
        <img
          src={image.src}
          alt=""
          draggable="false"
          style:left="{x}px"
          style:top="{y}px"
          style:width="{image.naturalWidth * scale}px"
          style:height="{image.naturalHeight * scale}px"
        />
        <span class="ring" style:inset="{margin}px" aria-hidden="true"></span>
      </button>
      <Range
        label={t("profile.cropZoom")}
        value={zoom}
        min={1}
        max={maxZoom}
        step={0.01}
        format={(v: number) => `${v.toFixed(1)}×`}
        onchange={(v: number) => {
          zoomTo(v);
        }}
      />
    </div>
  {/if}
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--ghost" disabled={busy} onclick={onCancel}>{t("common.cancel")}</button>
    <button type="button" class="pv-btn pv-btn--primary" disabled={busy || !image} onclick={() => void apply()}>
      {t("profile.cropApply")}
    </button>
  {/snippet}
</Modal>

<style>
  .crop {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--space-4);
  }

  .crop :global(.pv-range) {
    align-self: stretch;
  }

  .stage {
    position: relative;
    flex: none;
    padding: 0;
    border: 0;
    overflow: hidden;
    border-radius: var(--pv-radius-md);
    background: var(--bg-0);
    cursor: grab;
    touch-action: none;
    user-select: none;
  }

  .stage:active {
    cursor: grabbing;
  }

  .stage:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  img {
    position: absolute;
    max-width: none;
    pointer-events: none;
  }

  /* Everything outside the circle dimmed; the circle outlined. */
  .ring {
    position: absolute;
    border-radius: 50%;
    box-shadow:
      0 0 0 1px var(--line-strong),
      0 0 0 999px var(--scrim);
    pointer-events: none;
  }

  .error {
    margin: 0;
    color: var(--live);
  }
</style>
