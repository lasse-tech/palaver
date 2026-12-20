<!-- SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard -->
<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<script lang="ts" generics="T extends string">
  import type { Snippet } from "svelte";

  // Design-system RadioList: one of a few options as rows of native radios (↑/↓ choose, one tab stop), a lead such as
  // a presence dot, the label, the radio at the end.

  interface Option {
    value: T;
    label: string;
  }

  interface Props {
    /** The group's name for screen readers (no visible legend). */
    label: string;
    name: string;
    options: Option[];
    value: T;
    lead?: Snippet<[T]> | undefined;
    onChange: (value: T) => void;
  }

  let { label, name, options, value, lead, onChange }: Props = $props();
</script>

<fieldset class="pv-radios" aria-label={label}>
  {#each options as o (o.value)}
    {@const id = `${name}-${o.value}`}
    <label class={["pv-radio", value === o.value && "pv-radio--on"]} for={id}>
      {#if lead}<span class="pv-radio__lead" aria-hidden="true">{@render lead(o.value)}</span>{/if}
      <span class="pv-radio__text"><span class="pv-radio__label">{o.label}</span></span>
      <input
        type="radio"
        {id}
        {name}
        value={o.value}
        checked={value === o.value}
        class="pv-radio__input"
        onchange={() => {
          onChange(o.value);
        }}
      />
    </label>
  {/each}
</fieldset>
