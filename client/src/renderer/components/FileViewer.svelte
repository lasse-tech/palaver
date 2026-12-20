<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Api, Attachment } from "../lib/api";
  import { files, formatSize, save } from "../lib/attachments";
  import { i18n, t } from "../lib/i18n.svelte";
  import { parseMarkdown } from "../lib/markdown";
  import { errorText } from "../lib/messages";
  import { motionReduced } from "../lib/motion";
  import MarkdownBlocks from "./MarkdownBlocks.svelte";
  import Modal from "./Modal.svelte";
  import IconButton from "./ui/IconButton.svelte";

  interface Props {
    api: Api;
    channelId: number;
    file: Attachment;
    onClose: () => void;
  }

  let { api, channelId, file, onClose }: Props = $props();

  /** Object URL (images) or text (documents). */
  let content = $state<{ url: string; text: string } | null>(null);
  let error = $state("");
  let saving = $state(false);

  $effect(() => {
    const closed = new AbortController();
    void (async () => {
      try {
        const cached = await files.get(api, channelId, file.id);
        const text = file.kind === "image" ? "" : await cached.blob.text();
        if (!closed.signal.aborted) content = { url: cached.url, text };
      } catch (err) {
        if (!closed.signal.aborted) error = errorText(err);
      }
    })();
    return () => {
      closed.abort();
    };
  });

  /** Picture in fullscreen. */
  let frame = $state<HTMLElement>();
  let fullscreen = $state(false);
  const canFullscreen = document.fullscreenEnabled;

  async function toggleFullscreen(): Promise<void> {
    if (document.fullscreenElement) {
      await document.exitFullscreen();
      return;
    }
    // Android: free rotation.
    await window.palaver.fullscreenOrientation?.("free");
    await frame?.requestFullscreen();
  }

  // Touch fullscreen: vertical swipe to close (past 1/5 or flick), else spring back; pinch cancels.
  let swipe = $state<{ id: number; y0: number; t0: number; x0: number } | null>(null);
  let dragY = $state(0);
  /** Release animation running. */
  let settling = $state(false);
  const swipeMs = 180;

  function swipeStart(e: PointerEvent): void {
    if (!fullscreen || e.pointerType !== "touch") return;
    if (swipe) {
      swipe = null;
      dragY = 0;
      return;
    }
    swipe = { id: e.pointerId, y0: e.clientY, x0: e.clientX, t0: e.timeStamp };
    settling = false;
  }

  function swipeMove(e: PointerEvent): void {
    if (swipe?.id !== e.pointerId) return;
    const dy = e.clientY - swipe.y0;
    // Horizontal start: no swipe.
    if (dragY === 0 && Math.abs(e.clientX - swipe.x0) > Math.abs(dy) && Math.abs(dy) > 8) {
      swipe = null;
      return;
    }
    dragY = dy;
  }

  function swipeEnd(e: PointerEvent): void {
    if (swipe?.id !== e.pointerId) return;
    const height = frame?.clientHeight ?? window.innerHeight;
    const speed = Math.abs(dragY) / Math.max(1, e.timeStamp - swipe.t0);
    const away = Math.abs(dragY) > height / 5 || (speed > 0.5 && Math.abs(dragY) > 40);
    swipe = null;
    if (!away) {
      settling = !motionReduced();
      dragY = 0;
      return;
    }
    if (motionReduced()) {
      void leave();
      return;
    }
    settling = true;
    dragY = Math.sign(dragY) * height;
    setTimeout(() => void leave(), swipeMs);
  }

  function swipeCancel(e: PointerEvent): void {
    if (swipe?.id !== e.pointerId) return;
    swipe = null;
    settling = !motionReduced();
    dragY = 0;
  }

  async function leave(): Promise<void> {
    if (document.fullscreenElement) await document.exitFullscreen();
    onClose();
  }

  async function download(): Promise<void> {
    saving = true;
    try {
      await save(api, channelId, file.id, file.name);
    } catch (err) {
      error = errorText(err);
    } finally {
      saving = false;
    }
  }
</script>

<svelte:document onfullscreenchange={() => (fullscreen = frame !== undefined && document.fullscreenElement === frame)} />

<Modal title={file.name} wide ready={content !== null || error !== ""} {onClose}>
  <p class="meta">{formatSize(file.size, i18n.locale)} · {t("file.unencrypted")}</p>
  {#if error}
    <p class="error" role="alert">{error}</p>
  {:else if content}
    {#if file.kind === "image"}
      <figure
        class={["frame", fullscreen && "full"]}
        bind:this={frame}
        style:--swipe-fade={fullscreen ? String(1 - Math.min(1, Math.abs(dragY) / (frame?.clientHeight ?? 800))) : null}
        onpointerdown={swipeStart}
        onpointermove={swipeMove}
        onpointerup={swipeEnd}
        onpointercancel={swipeCancel}
      >
        <img
          src={content.url}
          alt={file.name}
          class:settling
          style:transform={dragY === 0 ? null : `translateY(${String(dragY)}px)`}
          style:--swipe-ms="{swipeMs}ms"
          ontransitionend={() => (settling = false)}
        />
        {#if canFullscreen}
          <span class="fullscreen">
            <IconButton
              icon={fullscreen ? "fullscreen-exit" : "fullscreen"}
              size="sm"
              label={fullscreen ? t("stream.fullscreenExit") : t("stream.fullscreen")}
              onclick={() => void toggleFullscreen()}
            />
          </span>
        {/if}
      </figure>
    {:else if file.kind === "markdown"}
      <div class="doc"><MarkdownBlocks blocks={parseMarkdown(content.text)} /></div>
    {:else}
      <pre class="doc">{content.text}</pre>
    {/if}
  {/if}
  {#snippet actions()}
    <button type="button" class="pv-btn pv-btn--secondary" disabled={saving} onclick={() => void download()}>
      {t("file.save")}
    </button>
    <button type="button" class="pv-btn pv-btn--primary" data-autofocus onclick={onClose}>{t("common.close")}</button>
  {/snippet}
</Modal>

<style>
  .meta {
    margin: calc(-1 * var(--space-2)) 0 var(--space-3);
    color: var(--fg-muted);
    font-size: 13px;
  }

  /* Picture width. */
  .frame {
    position: relative;
    width: fit-content;
    margin: 0 auto;
  }

  /* Corner button on a plate. */
  .fullscreen {
    position: absolute;
    top: var(--space-2);
    right: var(--space-2);
    display: flex;
    border-radius: var(--pv-radius-sm);
    background: color-mix(in srgb, var(--bg-100) 80%, transparent);
  }

  /* Backdrop fade via --swipe-fade (1 at rest, 0 at edge); vertical pan is the swipe. */
  .frame.full {
    width: auto;
    display: flex;
    align-items: center;
    justify-content: center;
    background: color-mix(in srgb, var(--bg-0) calc(var(--swipe-fade, 1) * 100%), transparent);
    touch-action: pinch-zoom;
  }

  .settling {
    transition: transform var(--swipe-ms) ease-out;
  }

  .frame.full img {
    max-width: 100%;
    max-height: 100%;
    border-radius: 0;
  }

  img {
    display: block;
    max-width: 100%;
    max-height: min(70vh, 900px);
    margin: 0 auto;
    object-fit: contain;
    border-radius: var(--pv-radius-sm);
  }

  .doc {
    max-height: min(65vh, 800px);
    overflow: auto;
    padding: var(--space-3);
    background: var(--bg-300);
    border-radius: var(--pv-radius-sm);
  }

  pre.doc {
    margin: 0;
    font: 400 var(--pv-ts-code) var(--pv-mono);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .error {
    color: var(--live);
  }
</style>
