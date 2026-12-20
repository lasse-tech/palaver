<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import type { ClassValue } from "svelte/elements";

  import type { Mentionable } from "../lib/markup";
  import { mentionRanges } from "../lib/markup";
  import { mentionBlocks, pieces } from "../lib/mentionblocks";

  interface Props {
    value?: string;
    textarea?: HTMLTextAreaElement | undefined;
    /** For mention highlighting. */
    members: Mentionable[];
    class?: ClassValue;
    /** Buttons before the text: drops the touch inset. */
    tools?: boolean;
    label: string;
    placeholder?: string | undefined;
    autofocus?: boolean;
    onkeydown?: (e: KeyboardEvent) => void;
    oninput?: () => void;
    onclick?: () => void;
    onblur?: () => void;
    onpaste?: (e: ClipboardEvent) => void;
    start?: Snippet | undefined;
    end?: Snippet | undefined;
  }

  let {
    value = $bindable(""),
    textarea = $bindable(),
    members,
    class: className,
    tools = false,
    label,
    placeholder,
    autofocus = false,
    onkeydown,
    oninput,
    onclick,
    onblur,
    onpaste,
    start,
    end,
  }: Props = $props();

  /** Server limit for a message. */
  const maxLength = 4000;

  let mirror = $state<HTMLDivElement>();

  // Focus on mount (editing a message): opened by the user's own action, not on page load.
  $effect(() => {
    if (autofocus) textarea?.focus();
  });
  const rangesOf = (v: string) => mentionRanges(v, members);
</script>

<div class={["pv-composer", tools && "tools", className]}>
  {@render start?.()}
  <div class="input">
    <div class="pv-composer__input mirror" aria-hidden="true" bind:this={mirror}>
      {#each pieces(value, mentionRanges(value, members)) as p, i (i)}{#if p.mention}<span class="mention">{p.text}</span>{:else}{p.text}{/if}{/each}
    </div>
    <textarea
      class="pv-composer__input"
      rows="1"
      maxlength={maxLength}
      use:mentionBlocks={rangesOf}
      onscroll={(e) => {
        if (mirror) mirror.scrollTop = e.currentTarget.scrollTop;
      }}
      bind:this={textarea}
      bind:value
      {oninput}
      {onclick}
      {onblur}
      {placeholder}
      aria-label={label}
      {onkeydown}
      {onpaste}
    ></textarea>
  </div>
  {@render end?.()}
</div>

<style>
  /* anchor for the emoji panel */
  .pv-composer {
    position: relative;
    padding: 7px;
    gap: 0;
  }

  .pv-composer textarea {
    height: auto;
    field-sizing: content;
  }

  /* textarea over a copy of its text with coloured mentions; own text transparent */
  .input {
    flex: 1;
    min-width: 0;
    display: grid;
  }

  .input > * {
    grid-area: 1 / 1;
  }

  .input textarea {
    color: transparent;
    caret-color: var(--fg);
    background: transparent;
  }

  .mirror {
    overflow: hidden;
    white-space: pre-wrap;
    overflow-wrap: break-word;
    pointer-events: none;
  }

  /* same metrics as the surrounding text (no weight, no padding) */
  .mention {
    color: var(--brass-text);
    background: var(--brass-tint);
    border-radius: 3px;
    box-shadow: 0 0 0 1px var(--brass-tint);
  }

  /* 14 px between icon, frame and text; one line as high as the 32 px buttons */
  .pv-composer__input {
    padding: calc((32px - 1lh) / 2) 7px;
  }

  .pv-composer textarea::placeholder {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* touch: 48 px buttons, one line centred between them */
  @media (pointer: coarse) {
    .pv-composer__input {
      min-height: var(--size-touch);
      padding-block: calc((var(--size-touch) - 1lh) / 2);
    }

    /* 13 px around each 22 px icon */
    .pv-composer {
      padding: 0;
      gap: 0;
    }

    .pv-composer__input {
      padding-inline: 0;
    }

    /* no button before the text: keep the icon's 13 px */
    .pv-composer:not(.tools) .pv-composer__input {
      padding-inline-start: calc((var(--size-touch) - 22px) / 2);
    }
  }

  /* focus shown by the composer's border */
  .pv-composer textarea:focus-visible {
    outline: none;
  }
</style>
