<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Block } from "../lib/markdown";
  import MarkdownBlocks from "./MarkdownBlocks.svelte";

  interface Props {
    /** A parsed message (lib/markup.ts parse). */
    blocks: Block[];
  }

  let { blocks }: Props = $props();
</script>

<!-- Rendered from the parsed tree; chat sizes. -->
<div class="msg"><MarkdownBlocks {blocks} /></div>

<style>
  /* Inline, including the last paragraph. */
  .msg {
    display: inline;
    white-space: normal;
  }

  .msg > :global(p:last-child) {
    display: inline;
  }

  /* Keep spaces. */
  .msg :global(:is(p, li, td, th, h1, h2, h3, h4, h5, h6)) {
    white-space: pre-wrap;
  }

  .msg :global(p) {
    margin: 0;
  }

  /* Blank line between paragraphs. */
  .msg :global(p:has(+ p)) {
    margin-bottom: 22px;
  }

  .msg :global(:is(pre, blockquote, ul, ol, .table, hr)) {
    margin: var(--space-1) 0;
  }

  .msg :global(.h) {
    margin: var(--space-1) 0 0;
    font: 700 var(--pv-ts-body) var(--pv-sans);
  }

  .msg :global(h1.h) {
    font-size: 18px;
    line-height: 26px;
  }

  .msg :global(h2.h) {
    font-size: 16px;
  }

  .msg :global(:first-child) {
    margin-top: 0;
  }

  .msg :global(:last-child) {
    margin-bottom: 0;
  }

  /* Code block without inline code styling. */
  .msg :global(pre code) {
    background: none;
    padding: 0;
  }

  .msg :global(:is(ul, ol)) {
    padding-left: var(--space-5);
  }
</style>
