<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  import type { Snippet } from "svelte";

  // Design system Checkbox: box, label, optional hint.

  interface Props {
    label: string;
    hint?: string | undefined;
    checked: boolean;
    disabled?: boolean;
    /** Shown beside the label, e.g. a badge. */
    after?: Snippet | undefined;
    onchange: (checked: boolean) => void;
  }

  let { label, hint, checked, disabled = false, after, onchange }: Props = $props();

  const id = `check-${Math.random().toString(36).slice(2)}`;
</script>

<div class="pv-check">
  <input
    {id}
    type="checkbox"
    class="pv-check__box"
    {checked}
    {disabled}
    aria-describedby={hint ? `${id}-hint` : undefined}
    onchange={(e) => {
      onchange(e.currentTarget.checked);
    }}
  />
  <label class="pv-check__label" for={id}>
    <span>{label} {#if after}{@render after()}{/if}</span>
    {#if hint}<span class="pv-check__hint" id="{id}-hint">{hint}</span>{/if}
  </label>
</div>
