<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import type { LinkPreview } from "../lib/preview";
  import IconButton from "./ui/IconButton.svelte";

  interface Props {
    preview: LinkPreview;
    /** Composer row: small image beside, remove button. */
    compact?: boolean;
    onRemove?: () => void;
    /** Hide button beside the card (not compact). */
    onHide?: () => void;
    /** Own message: the hide button removes the preview for everyone. */
    own?: boolean;
  }

  let { preview, compact = false, onRemove, onHide, own = false }: Props = $props();

  // Wide images large below, others small beside.
  const wide = $derived(!compact && !!preview.image && preview.image.width / preview.image.height >= 1.3);
  // Raster types only, no SVG.
  const src = $derived(preview.image ? `data:${preview.image.type};base64,${preview.image.data}` : "");

  function open(e: MouseEvent): void {
    e.preventDefault();
    void window.palaver.openExternal(preview.url);
  }
</script>

{#if compact}
  <div class="pv-linkpreview pv-linkpreview--compact">
    {#if preview.image}
      <img class="pv-linkpreview__thumb" {src} alt="" width={preview.image.width} height={preview.image.height} />
    {/if}
    <div class="pv-linkpreview__text">
      {#if preview.site}<div class="pv-linkpreview__site">{preview.site}</div>{/if}
      {#if preview.title}<div class="pv-linkpreview__title">{preview.title}</div>{/if}
    </div>
    {#if onRemove}
      <button type="button" class="pv-btn pv-btn--ghost pv-btn--sm" onclick={onRemove}>{t("text.previewRemove")}</button>
    {/if}
  </div>
{:else}
  <div class="pv-linkpreview-box">
    <a class={["pv-linkpreview", wide && "pv-linkpreview--wide"]} href={preview.url} title={preview.url} onclick={open}>
      <div class="pv-linkpreview__row">
        <div class="pv-linkpreview__text">
          {#if preview.site}<div class="pv-linkpreview__site">{preview.site}</div>{/if}
          {#if preview.title}<div class="pv-linkpreview__title">{preview.title}</div>{/if}
          {#if preview.description}<div class="pv-linkpreview__desc">{preview.description}</div>{/if}
        </div>
        {#if preview.image && !wide}
          <img
            class="pv-linkpreview__thumb"
            {src}
            alt=""
            width={preview.image.width}
            height={preview.image.height}
            loading="lazy"
          />
        {/if}
      </div>
      {#if preview.image && wide}
        <img
          class="pv-linkpreview__wide"
          {src}
          alt=""
          width={preview.image.width}
          height={preview.image.height}
          loading="lazy"
        />
      {/if}
    </a>
    {#if onHide}
      <IconButton icon="x" size="sm" label={t(own ? "text.previewRemove" : "text.previewHide")} class="pv-linkpreview__hide" onclick={onHide} />
    {/if}
  </div>
{/if}

<style>
  .pv-linkpreview {
    white-space: normal;
  }

  .pv-linkpreview__title {
    overflow-wrap: anywhere;
  }

  .pv-linkpreview__desc {
    line-clamp: 2;
  }
</style>
