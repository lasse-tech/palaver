<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { HeaderTemplate } from "../../lib/header";
  import { t } from "../../lib/i18n.svelte";
  import Icon from "./Icon.svelte";
  import IconButton from "./IconButton.svelte";
  import ServerIcon from "./ServerIcon.svelte";

  interface Props {
    template: HeaderTemplate;
    name: string;
    /** Line under the name; "" or absent: none. */
    subtitle?: string;
    /** Server address without scheme. */
    address: string;
    /** Server picture URL; absent: Palaver mark. */
    icon: string | undefined;
    /** Opens server details; absent: static. */
    onclick?: (() => void) | undefined;
    oncontextmenu?: ((e: MouseEvent) => void) | undefined;
    /** Tooltip of the server button. */
    title?: string;
    /** Folds the sidebar to a rail; absent: no fold button. */
    oncollapse?: (() => void) | undefined;
  }

  let { template, name, subtitle = "", address, icon, onclick, oncontextmenu, title, oncollapse }: Props = $props();

  // Picture height per template ("Palaver Gilden-Header").
  const iconSize: Record<HeaderTemplate, number> = {
    calm: 32,
    fibonacci: 55,
    seal: 64,
    switcher: 32,
    watermark: 132,
  };
  const chevron = $derived(template === "calm" || template === "switcher");
</script>

<header class={["head", `head--${template}`]}>
  <svelte:element
    this={onclick ? "button" : "div"}
    type={onclick ? "button" : undefined}
    class="server"
    title={onclick ? title : undefined}
    role={onclick ? undefined : "img"}
    aria-label={onclick ? undefined : name}
    {onclick}
    {oncontextmenu}
  >
    <span class="icon"><ServerIcon src={icon} size={iconSize[template]} /></span>
    <span class="text">
      <span class="name" title={name}>{name}</span>
      {#if subtitle}<span class="subtitle" title={subtitle}>{subtitle}</span>{/if}
      <!-- The slim heads (calm, switcher) have room for two lines: the subtitle takes the address's place. -->
      <span class={["address", subtitle && "address--slim-hidden"]}>{address}</span>
    </span>
    {#if chevron}<span class="chevron" aria-hidden="true"><Icon name="chevron-down" size={16} /></span>{/if}
  </svelte:element>
  {#if oncollapse}
    <IconButton icon="panel-left" size="sm" label={t("main.navCollapse")} onclick={oncollapse} />
  {/if}
</header>

<style>
  .head {
    position: relative;
    display: flex;
    align-items: center;
    gap: var(--space-1);
    border-bottom: 1px solid var(--line);
    overflow: hidden;
  }

  .server {
    position: relative;
    display: flex;
    align-items: center;
    flex: 1;
    min-width: 0;
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--fg);
    font: inherit;
    text-align: left;
  }

  button.server {
    cursor: pointer;
  }

  button.server:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }

  .icon {
    display: flex;
    flex: none;
  }

  .text {
    position: relative;
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
  }

  .name,
  .subtitle,
  .address {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .address {
    font: 500 var(--pv-ts-mono-sm) var(--pv-mono);
    color: var(--fg-muted);
  }

  .subtitle {
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-muted);
  }

  .head--calm .address--slim-hidden,
  .head--switcher .address--slim-hidden {
    display: none;
  }

  .chevron {
    display: flex;
    flex: none;
    color: var(--fg-muted);
  }

  /* A, calm: one 56 px row. */
  .head--calm {
    height: 56px;
    padding: 0 var(--space-2) 0 var(--space-4);
  }

  .head--calm .server {
    gap: 10px;
    height: 100%;
  }

  .head--calm .name {
    font: 600 var(--pv-ts-body-tight) var(--pv-sans);
  }

  .head--calm .address {
    font: 400 var(--pv-ts-caption) var(--pv-sans);
    color: var(--fg-subtle);
  }

  /* B, fibonacci: 89 px head, 55 px picture, gaps of 13 and 21. */
  .head--fibonacci {
    height: 89px;
    padding: 0 13px 0 21px;
  }

  .head--fibonacci .server {
    gap: 13px;
    height: 100%;
  }

  .head--fibonacci .name {
    display: flex;
    align-items: flex-end;
    height: 34px;
    font: var(--pv-fw-bold) 21px/26px var(--pv-display);
    letter-spacing: -0.01em;
  }

  .head--fibonacci .address {
    height: 21px;
    padding-top: 2px;
  }

  /* C, seal: picture centred above name and address. */
  .head--seal {
    padding: 21px var(--space-4) var(--space-4);
  }

  .head--seal .server {
    flex-direction: column;
    gap: var(--space-2);
    text-align: center;
    border-radius: var(--pv-radius-md);
  }

  .head--seal .text {
    align-items: center;
    gap: 2px;
    max-width: 100%;
  }

  .head--seal .name {
    font: var(--pv-fw-bold) 20px/24px var(--pv-display);
  }

  /* Fold button in the corner. */
  .head--seal :global(.pv-iconbtn) {
    position: absolute;
    top: var(--space-2);
    right: var(--space-2);
  }

  /* D, switcher: raised pill. */
  .head--switcher {
    height: 56px;
    padding: var(--space-2);
  }

  .head--switcher .server {
    gap: 10px;
    height: 40px;
    padding: 0 10px 0 4px;
    border-radius: var(--pv-radius-md);
    background: var(--bg-300);
  }

  .head--switcher .name {
    font: 600 var(--pv-ts-control-tight) var(--pv-sans);
  }

  .head--switcher .address {
    font: 500 11px/14px var(--pv-mono);
  }

  /* E, watermark: large faint picture behind the name. */
  .head--watermark {
    height: 72px;
    padding: 0 var(--space-2) 0 var(--space-4);
  }

  .head--watermark .server {
    height: 100%;
  }

  .head--watermark .icon {
    position: absolute;
    right: -26px;
    top: -30px;
    opacity: 0.16;
    pointer-events: none;
  }

  .head--watermark .text {
    gap: 2px;
  }

  .head--watermark .name {
    font: var(--pv-fw-bold) 22px/26px var(--pv-display);
    letter-spacing: -0.01em;
  }

  .head--watermark .address {
    color: var(--fg-subtle);
  }

  @media (hover: hover), (pointer: fine), (pointer: none) {
    .head--seal button.server:hover,
    .head--switcher button.server:hover {
      background: var(--bg-400);
    }

    .head--calm button.server:hover .name,
    .head--fibonacci button.server:hover .name,
    .head--watermark button.server:hover .name {
      color: var(--brass-text);
    }
  }
</style>
