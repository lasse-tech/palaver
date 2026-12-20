<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts">
  // Design system Range: native range input, value beside the label; onchange on release.

  import { percent } from "../../lib/format";

  interface Props {
    label: string;
    value: number;
    min?: number;
    max?: number;
    step?: number;
    format?: (v: number) => string;
    hint?: string | undefined;
    disabled?: boolean;
    onchange: (v: number) => void;
  }

  let { label, value, min = 0, max = 100, step = 1, format = percent, hint, disabled = false, onchange }: Props =
    $props();

  let moving = $state<number | null>(null);
  const shown = $derived(format(moving ?? value));

  const id = `range-${Math.random().toString(36).slice(2)}`;
</script>

<div class={["pv-range", disabled && "pv-range--disabled"]}>
  <div class="pv-range__top">
    <label class="pv-field__label" for={id}>{label}</label>
    <output class="pv-range__value" for={id}>{shown}</output>
  </div>
  <input
    {id}
    type="range"
    class="pv-range__input"
    {min}
    {max}
    {step}
    {value}
    {disabled}
    aria-valuetext={shown}
    aria-describedby={hint ? `${id}-hint` : undefined}
    oninput={(e) => (moving = Number(e.currentTarget.value))}
    onchange={(e) => {
      moving = null;
      onchange(Number(e.currentTarget.value));
    }}
  />
  {#if hint}<span class="pv-field__hint" id="{id}-hint">{hint}</span>{/if}
</div>
