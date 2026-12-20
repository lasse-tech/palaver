<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts" generics="T extends string">
  import Icon from "./Icon.svelte";
  import type { IconName } from "./icons";

  interface Option {
    value: T;
    label: string;
    icon?: IconName;
    disabled?: boolean;
  }

  interface Props {
    options: Option[];
    value: T;
    /** Accessible group name. */
    label: string;
    size?: "md" | "sm";
    /** Icons only; each label becomes its tooltip. */
    compact?: boolean;
    onChange: (value: T) => void;
  }

  let { options, value, label, size = "md", compact = false, onChange }: Props = $props();

  // Design system Segmented: radio group; arrow keys skip disabled options.
  function key(e: KeyboardEvent): void {
    const step = e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
    if (step === 0) return;
    e.preventDefault();
    const i = options.findIndex((o) => o.value === value);
    for (let k = 1; k <= options.length; k++) {
      const n = (i + step * k + options.length * 4) % options.length;
      const o = options[n];
      if (o && !o.disabled) {
        onChange(o.value);
        (e.currentTarget as HTMLElement).querySelectorAll("button")[n]?.focus();
        return;
      }
    }
  }
</script>

<div
  class={["pv-seg", compact && "pv-seg--compact", size === "sm" && "pv-seg--sm"]}
  role="radiogroup"
  aria-label={label}
  tabindex="-1"
  onkeydown={key}
>
  {#each options as o (o.value)}
    {@const on = o.value === value}
    <button
      type="button"
      role="radio"
      aria-checked={on}
      tabindex={on ? 0 : -1}
      disabled={o.disabled}
      title={compact ? o.label : undefined}
      aria-label={compact ? o.label : undefined}
      class={["pv-seg__opt", on && "pv-seg__opt--on"]}
      onclick={() => {
        if (!o.disabled) onChange(o.value);
      }}
    >
      {#if o.icon}<Icon name={o.icon} size={16} />{/if}
      {#if !(compact && o.icon)}<span class="pv-seg__txt" data-text={o.label}>{o.label}</span>{/if}
    </button>
  {/each}
</div>
