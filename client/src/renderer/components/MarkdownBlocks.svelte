<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import type { Block } from "../lib/markdown";
  import MarkdownInline from "./MarkdownInline.svelte";
  import Self from "./MarkdownBlocks.svelte";

  interface Props {
    blocks: Block[];
  }

  let { blocks }: Props = $props();
</script>

<!-- Renders the parsed tree (lib/markdown.ts) as elements. -->
{#each blocks as b, i (i)}
  {#if b.k === "heading"}
    <svelte:element this={`h${String(b.level)}`} class="h"><MarkdownInline nodes={b.children} /></svelte:element>
  {:else if b.k === "para"}
    <p><MarkdownInline nodes={b.children} /></p>
  {:else if b.k === "plain"}
    <MarkdownInline nodes={b.children} />
  {:else if b.k === "code"}
    <pre><code>{b.text}</code></pre>
  {:else if b.k === "quote"}
    <blockquote><Self blocks={b.children} /></blockquote>
  {:else if b.k === "list"}
    {#if b.ordered}
      <ol start={b.start}>
        {#each b.items as item, j (j)}
          <li>{#if item.task !== null}<span class={["check", item.task && "on"]} aria-label={t(item.task ? "file.taskDone" : "file.taskOpen")} role="img"></span>{/if}<Self blocks={item.children} /></li>
        {/each}
      </ol>
    {:else}
      <ul>
        {#each b.items as item, j (j)}
          <li class:task={item.task !== null}>{#if item.task !== null}<span class={["check", item.task && "on"]} aria-label={t(item.task ? "file.taskDone" : "file.taskOpen")} role="img"></span>{/if}<Self blocks={item.children} /></li>
        {/each}
      </ul>
    {/if}
  {:else if b.k === "hr"}
    <hr />
  {:else if b.k === "table"}
    <div class="table">
      <table>
        <thead>
          <tr>
            {#each b.head as cell, j (j)}<th style:text-align={b.align[j]}><MarkdownInline nodes={cell} /></th>{/each}
          </tr>
        </thead>
        <tbody>
          {#each b.rows as row, r (r)}
            <tr>
              {#each row as cell, j (j)}<td style:text-align={b.align[j]}><MarkdownInline nodes={cell} /></td>{/each}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
{/each}

<style>
  .h {
    margin: var(--space-3) 0 var(--space-2);
    font-family: var(--pv-display);
    line-height: 1.25;
  }

  h1.h {
    font-size: 22px;
  }

  h2.h {
    font-size: 19px;
  }

  h3.h {
    font-size: 16px;
  }

  h4.h,
  h5.h,
  h6.h {
    font-size: 14px;
  }

  p {
    margin: 0 0 var(--space-2);
  }

  pre {
    margin: 0 0 var(--space-2);
    padding: var(--space-2) var(--space-3);
    background: var(--bg-400);
    border-radius: var(--pv-radius-sm);
    overflow-x: auto;
    white-space: pre;
  }

  pre code {
    font: 400 var(--pv-ts-code) var(--pv-mono);
  }

  blockquote {
    margin: 0 0 var(--space-2);
    padding-left: var(--space-3);
    border-left: 3px solid var(--line-strong);
    color: var(--fg-muted);
  }

  ul,
  ol {
    margin: 0 0 var(--space-2);
    padding-left: var(--space-5);
  }

  /* Task checkbox, drawn. */
  .check {
    display: inline-block;
    width: 12px;
    height: 12px;
    margin-right: var(--space-2);
    border: 1.5px solid var(--line-strong);
    border-radius: 3px;
    vertical-align: -1px;
  }

  .check.on {
    border-color: var(--brass);
    background: var(--brass);
  }

  li.task {
    list-style: none;
    margin-left: calc(-1 * var(--space-4));
  }

  hr {
    border: none;
    border-top: 1px solid var(--line);
    margin: var(--space-3) 0;
  }

  .table {
    overflow-x: auto;
    margin: 0 0 var(--space-2);
  }

  table {
    border-collapse: collapse;
  }

  th,
  td {
    padding: var(--space-1) var(--space-2);
    border: 1px solid var(--line);
  }

  th {
    background: var(--bg-300);
    font-weight: 600;
  }
</style>
