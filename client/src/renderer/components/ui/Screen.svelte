<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  // Design system Screen: full-screen view, scrolling body (max 440 px), fixed footer; with onsubmit a form.

  interface Props {
    title: string;
    caption?: string | undefined;
    leading?: Snippet | undefined;
    actions?: Snippet | undefined;
    footer?: Snippet | undefined;
    onsubmit?: ((e: SubmitEvent) => void) | undefined;
    oninput?: ((e: Event & { currentTarget: HTMLFormElement }) => void) | undefined;
    children: Snippet;
  }

  let { title, caption, leading, actions, footer, onsubmit, oninput, children }: Props = $props();

  const id = `screen-${Math.random().toString(36).slice(2)}`;
</script>

<svelte:element
  this={onsubmit ? "form" : "section"}
  class="pv-screen"
  aria-labelledby="{id}-title"
  novalidate={onsubmit ? true : undefined}
  {onsubmit}
  {oninput}
>
  <div class="pv-screen__head">
    {#if leading}<div class="pv-screen__lead">{@render leading()}</div>{/if}
    <div class="pv-screen__titles">
      <h1 class="pv-screen__title" id="{id}-title" tabindex="-1">{title}</h1>
      {#if caption}<span class="pv-screen__caption">{caption}</span>{/if}
    </div>
    {#if actions}<div class="pv-screen__actions">{@render actions()}</div>{/if}
  </div>
  <div class="pv-screen__body"><div class="pv-screen__content">{@render children()}</div></div>
  {#if footer}<div class="pv-screen__foot"><div class="pv-screen__content">{@render footer()}</div></div>{/if}
</svelte:element>
