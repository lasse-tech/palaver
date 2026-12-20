<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import type { Inline } from "../lib/markdown";
  import Self from "./MarkdownInline.svelte";

  interface Props {
    nodes: Inline[];
  }

  let { nodes }: Props = $props();

  function open(e: MouseEvent, url: string): void {
    e.preventDefault();
    void window.palaver.openExternal(url);
  }
</script>

<!-- Elements from the parsed tree (lib/markdown.ts), never HTML. -->
{#each nodes as n, i (i)}
  {#if n.k === "text"}{n.text}{:else if n.k === "code"}<code>{n.text}</code>{:else if n.k === "br"}<br />{:else if n.k === "mention"}<span class={["pv-mention", n.me && "me"]}>@{n.name === "" ? t("text.deleted") : n.name}</span>{:else if n.k === "strong"}<strong><Self nodes={n.children} /></strong>{:else if n.k === "em"}<em><Self nodes={n.children} /></em>{:else if n.k === "del"}<del><Self nodes={n.children} /></del>{:else if n.k === "link" && n.href !== null}{@const href = n.href}<a {href} title={href} onclick={(e) => { open(e, href); }}><Self nodes={n.children} /></a>{:else if n.k === "link"}<Self nodes={n.children} />{/if}
{/each}

<style>
  a {
    color: var(--brass-text);
    text-decoration: underline;
    text-underline-offset: 2px;
    overflow-wrap: anywhere;
  }
</style>
