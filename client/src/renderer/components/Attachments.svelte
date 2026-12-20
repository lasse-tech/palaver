<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { SvelteMap, SvelteSet } from "svelte/reactivity";

  import type { Api, Attachment } from "../lib/api";
  import { files as cache, formatSize, posterUrl, save } from "../lib/attachments";
  import { i18n, t } from "../lib/i18n.svelte";
  import { parseMarkdown } from "../lib/markdown";
  import { errorText } from "../lib/messages";
  import FileViewer from "./FileViewer.svelte";
  import MarkdownBlocks from "./MarkdownBlocks.svelte";
  import Icon from "./ui/Icon.svelte";
  import IconButton from "./ui/IconButton.svelte";

  interface Props {
    api: Api;
    channelId: number;
    files: Attachment[];
  }

  let { api, channelId, files }: Props = $props();

  /** Text preview size, bytes. */
  const headBytes = 4096;

  const media = $derived(files.filter((f) => f.kind === "image" || f.kind === "video"));
  const documents = $derived(files.filter((f) => f.kind === "text" || f.kind === "markdown"));

  /** Object URLs of loaded images and started videos, by id. */
  const urls = new SvelteMap<number, string>();
  /** Beginnings of text files, by id; "" while loading. */
  const heads = new SvelteMap<number, { text: string; cut: boolean }>();
  const failed = new SvelteSet<number>();
  /** Videos without a decodable picture. */
  const noPicture = new SvelteSet<number>();
  /** Object URLs of the videos' still pictures, by id. */
  const posters = new SvelteMap<number, string>();
  let viewing = $state<Attachment | null>(null);
  let error = $state("");

  /** Object URLs of the videos' captions, by video id; own URLs, released with the component. */
  const captionUrls = new SvelteMap<number, string>();
  $effect(() => () => {
    for (const url of captionUrls.values()) URL.revokeObjectURL(url);
  });

  /** A video's captions: the WebVTT file of the same message with its name ("clip.mp4" → "clip.vtt"). */
  function captionsOf(f: Attachment): Attachment | undefined {
    const name = `${f.name.replace(/\.[^.]*$/, "")}.vtt`.toLowerCase();
    return files.find((c) => c.kind === "text" && c.name.toLowerCase() === name);
  }

  function load(f: Attachment): void {
    if (urls.has(f.id) || failed.has(f.id)) return;
    const c = f.kind === "video" ? captionsOf(f) : undefined;
    // Captions before the video, so the track is there when it starts; a video plays without them.
    const captions = c
      ? cache.get(api, channelId, c.id).then(
          // Served as text/plain; Firefox takes captions as text/vtt only.
          (x) => URL.createObjectURL(new Blob([x.blob], { type: "text/vtt" })),
          () => undefined,
        )
      : Promise.resolve(undefined);
    cache.get(api, channelId, f.id).then(
      async (v) => {
        const url = await captions;
        if (url) captionUrls.set(f.id, url);
        urls.set(f.id, v.url);
      },
      () => failed.add(f.id),
    );
  }

  // Load images and video posters.
  $effect(() => {
    for (const f of media) {
      if (f.kind === "image") load(f);
      else if (f.poster && !posters.has(f.id)) {
        posterUrl(api, channelId, f.id).then(
          (u) => posters.set(f.id, u),
          () => undefined,
        );
      }
    }
  });

  $effect(() => {
    for (const f of documents) {
      if (heads.has(f.id) || failed.has(f.id)) continue;
      heads.set(f.id, { text: "", cut: false });
      api.attachmentHead(channelId, f.id, headBytes).then(
        async (blob) => {
          const cut = f.size > headBytes;
          let text = new TextDecoder().decode(await blob.arrayBuffer());
          // Cut at the last whole line.
          if (cut) text = text.slice(0, Math.max(text.lastIndexOf("\n"), 0));
          heads.set(f.id, { text, cut });
        },
        () => failed.add(f.id),
      );
    }
  });

  /** Aspect ratio from the stated pixel size. */
  function box(f: Attachment): string {
    const w = f.width ?? 16;
    const h = f.height ?? 9;
    return `${String(w)} / ${String(h)}`;
  }

  /** Max tile size, px. */
  const tileMax = { width: 420, height: 320 };

  /** Tile width: picture width at max tile height, capped. */
  function tileWidth(f: Attachment): string {
    const w = f.width ?? 16;
    const h = f.height ?? 9;
    const limits = [`${String(tileMax.width)}px`, `${String(Math.round((tileMax.height * w) / h))}px`];
    if (f.width) limits.push(`${String(f.width)}px`);
    return `min(100%, ${limits.join(", ")})`;
  }

  async function download(f: Attachment): Promise<void> {
    error = "";
    try {
      await save(api, channelId, f.id, f.name);
    } catch (err) {
      error = errorText(err);
    }
  }
</script>

{#if media.length > 0}
  <div class="media">
    {#each media as f (f.id)}
      {@const url = urls.get(f.id)}
      <figure class="tile" style:aspect-ratio={box(f)} style:width={tileWidth(f)}>
        {#if failed.has(f.id)}
          <div class="placeholder"><Icon name="file" size={22} /><span>{t("file.failed")}</span></div>
        {:else if f.kind === "image"}
          {#if url}
            <button type="button" class="open" title={f.name} onclick={() => (viewing = f)}>
              <img src={url} alt={f.name} />
            </button>
          {:else}
            <div class="skeleton pv-skeleton" aria-hidden="true"></div>
            <span class="pv-visually-hidden" role="status">{t("file.loading")}</span>
          {/if}
        {:else if noPicture.has(f.id)}
          <div class="placeholder"><Icon name="file" size={22} /><span class="note">{t("file.noPicture")}</span></div>
        {:else if url}
          <video
            src={url}
            poster={posters.get(f.id)}
            controls
            autoplay
            preload="metadata"
            onloadedmetadata={(e) => {
              if (e.currentTarget.videoWidth === 0) noPicture.add(f.id);
            }}
          >
            <track kind="captions" src={captionUrls.get(f.id)} label={t("file.captions")} default />
          </video>
        {:else if posters.has(f.id)}
          <button type="button" class="still" title={t("file.play")} aria-label={`${t("file.play")}: ${f.name}`} onclick={() => { load(f); }}>
            <img src={posters.get(f.id)} alt="" />
            <span class="badge"><Icon name="play" size={28} /></span>
          </button>
        {:else}
          <button type="button" class="placeholder play" title={t("file.play")} onclick={() => { load(f); }}>
            <Icon name="play" size={28} />
            <span class="name">{f.name}</span>
            <span class="size">{formatSize(f.size, i18n.locale)}</span>
          </button>
        {/if}
        <div class="bar">
          <IconButton icon="download" size="sm" label={t("file.saveName", { name: f.name })} onclick={() => void download(f)} />
        </div>
      </figure>
    {/each}
  </div>
{/if}

{#each documents as f (f.id)}
  {@const head = heads.get(f.id)}
  <div class="doc">
    <div class="head">
      <Icon name="file" size={18} />
      <span class="name" title={f.name}>{f.name}</span>
      <span class="size">{formatSize(f.size, i18n.locale)}</span>
      <IconButton icon="download" size="sm" label={t("file.saveName", { name: f.name })} onclick={() => void download(f)} />
    </div>
    {#if failed.has(f.id)}
      <p class="note">{t("file.failed")}</p>
    {:else if head && head.text !== ""}
      <button
        type="button"
        class={["preview", head.cut && "cut"]}
        title={t("file.open")}
        aria-label={t("file.openName", { name: f.name })}
        onclick={() => (viewing = f)}
      >
        {#if f.kind === "markdown"}
          <div class="md"><MarkdownBlocks blocks={parseMarkdown(head.text)} /></div>
        {:else}
          <pre>{head.text}</pre>
        {/if}
      </button>
    {/if}
  </div>
{/each}

{#if error}<p class="note error" role="alert">{error}</p>{/if}

{#if viewing}
  <FileViewer {api} {channelId} file={viewing} onClose={() => (viewing = null)} />
{/if}

<style>
  .media {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-top: var(--space-1);
  }

  .tile {
    position: relative;
    margin: 0;
    /* width: tileWidth() */
    max-height: 320px;
    border-radius: var(--pv-radius-md);
    overflow: hidden;
    background: var(--bg-300);
  }

  .open {
    display: block;
    width: 100%;
    height: 100%;
    padding: 0;
    border: none;
    background: none;
    cursor: zoom-in;
  }

  img,
  video {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: contain;
    background: var(--bg-400);
  }

  .placeholder {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: var(--space-1);
    width: 100%;
    height: 100%;
    min-height: 120px;
    border: none;
    background: var(--bg-300);
    color: var(--fg-muted);
    font: inherit;
  }

  /* Skeleton filling the tile. */
  .skeleton {
    width: 100%;
    height: 100%;
    min-height: 120px;
    border-radius: 0;
  }

  .play {
    cursor: pointer;
  }

  .still {
    position: relative;
    display: block;
    width: 100%;
    height: 100%;
    padding: 0;
    border: none;
    background: none;
    cursor: pointer;
  }

  .still .badge {
    position: absolute;
    inset: 50% auto auto 50%;
    display: grid;
    place-items: center;
    width: 56px;
    height: 56px;
    border-radius: 50%;
    transform: translate(-50%, -50%);
    background: color-mix(in srgb, var(--bg-200) 80%, transparent);
    color: var(--fg);
  }

  .placeholder .note {
    max-width: 80%;
    text-align: center;
  }

  .play .name {
    max-width: 90%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg);
  }

  .size {
    color: var(--fg-muted);
    font-size: 12px;
    white-space: nowrap;
  }

  .bar {
    position: absolute;
    top: var(--space-1);
    right: var(--space-1);
    border-radius: var(--pv-radius-sm);
    background: var(--bg-200);
    opacity: 0;
  }

  .tile:focus-within .bar {
    opacity: 1;
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .tile:hover .bar {
      opacity: 1;
    }

    .play:hover {
      color: var(--fg);
    }

    .still:hover .badge {
      background: var(--bg-200);
    }
  }

  @media (hover: none) and (pointer: coarse) {
    .bar {
      opacity: 1;
    }
  }

  .doc {
    max-width: 560px;
    margin-top: var(--space-1);
    border: 1px solid var(--line);
    border-radius: var(--pv-radius-md);
    background: var(--bg-300);
    overflow: hidden;
  }

  .head {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-1) var(--space-1) var(--space-1) var(--space-3);
    color: var(--fg-muted);
  }

  .head .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg);
    font-weight: 600;
  }

  .preview {
    display: block;
    width: 100%;
    max-height: 220px;
    padding: var(--space-2) var(--space-3);
    border: none;
    border-top: 1px solid var(--line);
    background: var(--bg-200);
    color: var(--fg);
    font: inherit;
    text-align: left;
    overflow: hidden;
    cursor: pointer;
  }

  .preview.cut,
  .preview:has(.md) {
    mask-image: linear-gradient(to bottom, var(--fg) 70%, transparent);
  }

  .preview pre {
    margin: 0;
    font: 400 var(--pv-ts-code) var(--pv-mono);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .note {
    margin: var(--space-1) 0 0;
    padding: 0 var(--space-3) var(--space-2);
    color: var(--fg-muted);
    font-size: 13px;
  }

  .note.error {
    color: var(--live);
  }
</style>
