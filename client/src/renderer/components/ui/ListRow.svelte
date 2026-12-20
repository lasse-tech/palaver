<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  import Icon from "./Icon.svelte";
  import type { IconName } from "./icons";

  // Design-system ListRow; boxed: picker control; no onclick: static, no chevron.

  interface Props {
    icon?: IconName | undefined;
    label: string;
    summary?: string | undefined;
    boxed?: boolean;
    /** Name, icon and chevron in live: opens a destructive flow (never acts itself). */
    danger?: boolean;
    trailing?: Snippet | undefined;
    onclick?: (() => void) | undefined;
  }

  let { icon, label, summary, boxed = false, danger = false, trailing, onclick }: Props = $props();
</script>

{#if onclick}
  <button type="button" class={["pv-row", boxed && "pv-row--boxed", danger && "pv-row--danger"]} {onclick}>
  {#if icon}<Icon name={icon} size={20} />{/if}
  <span class="pv-row__text">
    <span class="pv-row__label">{label}</span>
    {#if summary}<span class="pv-row__summary">{summary}</span>{/if}
  </span>
    {#if trailing}{@render trailing()}{:else}<span class="pv-row__chev"><Icon name="chevron-right" size={18} /></span>{/if}
  </button>
{:else}
  <div class={["pv-row", "pv-row--static", boxed && "pv-row--boxed"]}>
  {#if icon}<Icon name={icon} size={20} />{/if}
  <span class="pv-row__text">
    <span class="pv-row__label">{label}</span>
    {#if summary}<span class="pv-row__summary">{summary}</span>{/if}
  </span>
    {#if trailing}{@render trailing()}{/if}
  </div>
{/if}
